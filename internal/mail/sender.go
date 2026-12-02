package mail

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	defaultTimeout      = 3 * time.Minute
	defaultMaxReadBytes = 1 << 20 // 1 MiB cap on server responses per message
	epubContentType     = gomail.ContentType("application/epub+zip")
	dialStep            = "dial smtp server"
	sendStep            = "send epub mail"
	minValidSMTPCode    = 400
	maxValidSMTPCode    = 599
)

var (
	errInvalidAddress    = errors.New("invalid email address")
	errSMTPReplyTooLarge = errors.New("smtp reply exceeded limit")

	authSentinelErrors = []error{
		gomail.ErrPlainAuthNotSupported,
		gomail.ErrLoginAuthNotSupported,
		gomail.ErrCramMD5AuthNotSupported,
		gomail.ErrXOauth2AuthNotSupported,
		gomail.ErrSCRAMSHA1AuthNotSupported,
		gomail.ErrSCRAMSHA1PLUSAuthNotSupported,
		gomail.ErrSCRAMSHA256AuthNotSupported,
		gomail.ErrSCRAMSHA256PLUSAuthNotSupported,
		gomail.ErrNTLMAuthNotSupported,
		gomail.ErrNoSupportedAuthDiscovered,
	}

	preferredTLSAuthOrder = []gomail.SMTPAuthType{
		gomail.SMTPAuthSCRAMSHA256PLUS,
		gomail.SMTPAuthSCRAMSHA256,
		gomail.SMTPAuthSCRAMSHA1PLUS,
		gomail.SMTPAuthSCRAMSHA1,
		gomail.SMTPAuthNTLM,
		gomail.SMTPAuthCramMD5,
		gomail.SMTPAuthPlain,
		gomail.SMTPAuthLogin,
	}
)

type Config struct {
	Timeout     time.Duration
	DialContext gomail.DialContextFunc
	TLSConfig   *tls.Config
}

type Sender struct {
	timeout      time.Duration
	maxReadBytes int64
	dialContext  gomail.DialContextFunc
	tlsConfig    *tls.Config
}

var _ domain.MailSender = (*Sender)(nil)

func NewSender(cfg Config) *Sender {
	return &Sender{
		timeout:      cmp.Or(cfg.Timeout, defaultTimeout),
		maxReadBytes: defaultMaxReadBytes,
		dialContext:  cfg.DialContext,
		tlsConfig:    cfg.TLSConfig,
	}
}

func (s *Sender) SendEPUB(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
	message, err := buildMessage(delivery, book)
	if err != nil {
		return sanitizedError("build message", err)
	}

	msgCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	tracker := &connTracker{}
	stopWatch := context.AfterFunc(msgCtx, tracker.closeAll)
	defer func() {
		stopWatch()
		tracker.closeAll()
	}()

	client, err := s.newClient(delivery.SMTP, tracker)
	if err != nil {
		return sanitizedError("create smtp client", err)
	}

	if err := client.DialWithContext(msgCtx); err != nil {
		return sanitizedError(dialStep, resolveSendFailure(msgCtx, tracker, err))
	}

	sendErr := client.Send(message)
	_ = client.Close()

	if message.IsDelivered() {
		return nil
	}

	if sendErr != nil {
		return sanitizedError(sendStep, resolveSendFailure(msgCtx, tracker, sendErr))
	}

	if err := message.SendError(); err != nil {
		return sanitizedError(sendStep, resolveSendFailure(msgCtx, tracker, err))
	}

	return nil
}

func resolveSendFailure(msgCtx context.Context, tracker *connTracker, err error) error {
	if tracker.replyOverflow.Load() {
		return errSMTPReplyTooLarge
	}

	if ctxErr := msgCtx.Err(); ctxErr != nil {
		return ctxErr
	}

	return err
}

func (s *Sender) newClient(smtp domain.SMTPSettings, tracker *connTracker) (*gomail.Client, error) {
	return gomail.NewClient(smtp.Host, s.clientOptions(smtp, tracker)...)
}

func (s *Sender) clientOptions(smtp domain.SMTPSettings, tracker *connTracker) []gomail.Option {
	options := []gomail.Option{
		gomail.WithPort(smtp.Port),
		gomail.WithTimeout(s.timeout),
		gomail.WithDialContextFunc(s.makeDialContext(smtp, tracker)),
	}

	if smtp.Security == domain.SMTPSecurityTLS {
		options = append(options, gomail.WithSSL())
	} else {
		options = append(options, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}

	if username := smtpUsername(smtp); username != "" {
		options = append(options,
			gomail.WithUsername(username),
			gomail.WithPassword(smtpPassword(smtp)),
			// Explicit encrypted preference order avoids go-mail's DialContextFunc
			// implicit-TLS flag quirk where AutoDiscover drops PLAIN/LOGIN.
			gomail.WithOpportunisticSMTPAuth(preferredTLSAuthOrder...),
		)
	}

	if s.tlsConfig != nil {
		options = append(options, gomail.WithTLSConfig(s.tlsConfig))
	}

	return options
}

func (s *Sender) makeDialContext(smtp domain.SMTPSettings, tracker *connTracker) gomail.DialContextFunc {
	baseDial := s.dialContext
	if baseDial == nil {
		var dialer net.Dialer
		baseDial = dialer.DialContext
	}

	return func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		rawConn, err := baseDial(dialCtx, network, addr)
		if err != nil {
			return nil, err
		}

		if !tracker.track(rawConn) {
			return nil, context.Canceled
		}

		return s.wrapSMTPConn(dialCtx, smtp, tracker, rawConn)
	}
}

func (s *Sender) wrapSMTPConn(
	dialCtx context.Context,
	smtp domain.SMTPSettings,
	tracker *connTracker,
	rawConn net.Conn,
) (net.Conn, error) {
	limited := &readLimitConn{
		Conn:      rawConn,
		remaining: s.maxReadBytes,
		overflow:  &tracker.replyOverflow,
	}
	if smtp.Security != domain.SMTPSecurityTLS {
		return limited, nil
	}

	if _, alreadyTLS := rawConn.(*tls.Conn); alreadyTLS {
		return limited, nil
	}

	tlsConn := tls.Client(limited, s.tlsConfigForHost(smtp.Host))
	if err := tlsConn.HandshakeContext(dialCtx); err != nil {
		_ = rawConn.Close()
		return nil, err
	}

	return tlsConn, nil
}

func (s *Sender) tlsConfigForHost(host string) *tls.Config {
	if s.tlsConfig != nil {
		cfg := s.tlsConfig.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}

		return cfg
	}

	return &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}
}

func buildMessage(delivery domain.KindleDelivery, book domain.EPUBBook) (*gomail.Msg, error) {
	message := gomail.NewMsg()
	if err := message.From(delivery.SMTP.SenderEmail); err != nil {
		return nil, errInvalidAddress
	}

	if err := message.To(delivery.KindleEmail); err != nil {
		return nil, errInvalidAddress
	}

	message.Subject(book.Title)
	message.SetBodyString(gomail.TypeTextPlain, book.Title)
	message.AttachReadSeeker(
		book.Filename,
		bytes.NewReader(book.Data),
		gomail.WithFileContentType(epubContentType),
	)

	return message, nil
}

type connTracker struct {
	mu            sync.Mutex
	closed        bool
	conns         []net.Conn
	replyOverflow atomic.Bool
}

func (t *connTracker) track(conn net.Conn) bool {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		_ = conn.Close()
		return false
	}

	t.conns = append(t.conns, conn)
	t.mu.Unlock()

	return true
}

func (t *connTracker) closeAll() {
	t.mu.Lock()
	t.closed = true
	conns := t.conns
	t.conns = nil
	t.mu.Unlock()

	for _, conn := range conns {
		_ = conn.Close()
	}
}

type readLimitConn struct {
	net.Conn
	mu        sync.Mutex
	remaining int64
	overflow  *atomic.Bool
}

func (c *readLimitConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	remaining := c.remaining
	c.mu.Unlock()

	if remaining <= 0 {
		c.overflow.Store(true)
		return 0, errSMTPReplyTooLarge
	}

	buf := p
	if int64(len(buf)) > remaining {
		buf = buf[:remaining]
	}

	n, err := c.Conn.Read(buf)
	if n > 0 {
		c.mu.Lock()
		c.remaining -= int64(n)
		c.mu.Unlock()
	}

	return n, err
}

func smtpUsername(smtp domain.SMTPSettings) string {
	if smtp.User == nil {
		return ""
	}

	return *smtp.User
}

func smtpPassword(smtp domain.SMTPSettings) string {
	if smtp.Password == nil {
		return ""
	}

	return *smtp.Password
}
