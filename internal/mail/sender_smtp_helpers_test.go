package mail

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type smtpServer struct {
	address           string
	tlsConfig         *tls.Config
	implicitTLS       bool
	authUser          string
	authPass          string
	omitAuthExt       bool
	rejectAuth        bool
	echoRawAuth       bool
	authRejectCode    int
	rejectData        bool
	rejectDataCode    int
	rejectDataMessage string
	closeAfterData    bool
	greetingWait      time.Duration
	oversizedGreet    bool
	enteredData       chan struct{}
	stallData         <-chan struct{}
	messages          chan capturedMail
	startTLS          atomic.Bool
	wg                sync.WaitGroup
}

func startSMTPServer(t *testing.T, server *smtpServer) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	server.address = listener.Addr().String()
	server.wg.Add(1)
	go func() {
		defer server.wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			server.wg.Add(1)
			go func() {
				defer server.wg.Done()
				defer conn.Close()

				if err := server.serveConnection(conn); err != nil {
					t.Logf("smtp connection: %v", err)
				}
			}()
		}
	}()

	t.Cleanup(func() {
		_ = listener.Close()
		server.wg.Wait()
	})
}

func (s *smtpServer) serveConnection(conn net.Conn) error {
	if s.implicitTLS {
		tlsConn := tls.Server(conn, s.tlsConfig)
		if err := tlsConn.Handshake(); err != nil {
			return err
		}

		conn = tlsConn
	}

	session := &smtpSession{
		server: s,
		conn:   conn,
		reader: bufio.NewReader(conn),
		writer: bufio.NewWriter(conn),
	}

	if s.greetingWait > 0 {
		time.Sleep(s.greetingWait)
	}

	if s.oversizedGreet {
		_ = session.replyMultiline(220, []string{strings.Repeat("A", 4096), "127.0.0.1 ESMTP"})
		return nil
	}

	if err := session.reply(220, "127.0.0.1 ESMTP"); err != nil {
		return err
	}

	return session.run()
}

type smtpSession struct {
	server    *smtpServer
	conn      net.Conn
	reader    *bufio.Reader
	writer    *bufio.Writer
	encrypted bool
	mailFrom  string
	rcptTo    []string
}

func (s *smtpSession) run() error {
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return err
		}

		done, err := s.handleCommand(strings.TrimRight(line, "\r\n"))
		if err != nil {
			return err
		}

		if done {
			return nil
		}
	}
}

func (s *smtpSession) handleCommand(line string) (bool, error) {
	upper := strings.ToUpper(line)

	switch {
	case strings.HasPrefix(upper, "EHLO "):
		return false, s.replyEHLO()
	case strings.HasPrefix(upper, "HELO "):
		return false, s.reply(250, "127.0.0.1")
	case strings.HasPrefix(upper, "STARTTLS"):
		return false, s.startTLS()
	case strings.HasPrefix(upper, "AUTH PLAIN"):
		return false, s.authenticate(line)
	case strings.HasPrefix(upper, "MAIL FROM:"):
		s.mailFrom = strings.TrimSpace(line[len("MAIL FROM:"):])
		return false, s.reply(250, "OK")
	case strings.HasPrefix(upper, "RCPT TO:"):
		s.rcptTo = append(s.rcptTo, strings.TrimSpace(line[len("RCPT TO:"):]))
		return false, s.reply(250, "OK")
	case upper == "DATA":
		return false, s.receiveData()
	case upper == "RSET":
		s.mailFrom = ""
		s.rcptTo = nil
		return false, s.reply(250, "OK")
	case upper == "NOOP":
		return false, s.reply(250, "OK")
	case upper == "QUIT":
		if err := s.reply(221, "Bye"); err != nil {
			return true, err
		}

		return true, nil
	default:
		return false, s.reply(501, "Syntax error")
	}
}

func (s *smtpSession) replyEHLO() error {
	lines := []string{"127.0.0.1"}
	if !s.server.omitAuthExt {
		lines = append(lines, "AUTH PLAIN")
	}
	if !s.encrypted && s.server.tlsConfig != nil {
		lines = append(lines, "STARTTLS")
	}

	return s.replyMultiline(250, lines)
}

func (s *smtpSession) startTLS() error {
	if s.server.tlsConfig == nil {
		return s.reply(454, "TLS not available")
	}

	if err := s.reply(220, "Ready to start TLS"); err != nil {
		return err
	}

	tlsConn := tls.Server(s.conn, s.server.tlsConfig)
	if err := tlsConn.Handshake(); err != nil {
		return err
	}

	s.conn = tlsConn
	s.reader = bufio.NewReader(tlsConn)
	s.writer = bufio.NewWriter(tlsConn)
	s.encrypted = true
	s.server.startTLS.Store(true)

	return nil
}

func (s *smtpSession) authenticate(line string) error {
	fields := strings.Fields(line)
	if len(fields) != 3 {
		return s.reply(501, "Syntax error")
	}

	credentials, err := base64.StdEncoding.DecodeString(fields[2])
	if err != nil {
		return s.reply(501, "Invalid credentials")
	}

	parts := strings.Split(string(credentials), "\x00")
	details := line
	if !s.server.echoRawAuth && len(parts) == 3 {
		details = parts[1] + ":" + parts[2]
	}

	if s.server.rejectAuth || len(parts) != 3 || parts[1] != s.server.authUser || parts[2] != s.server.authPass {
		code := s.server.authRejectCode
		if code == 0 {
			code = 535
		}
		return s.reply(code, "Authentication failed: "+details)
	}

	return s.reply(235, "Authentication successful")
}

func (s *smtpSession) receiveData() error {
	if err := s.reply(354, "End data with <CR><LF>.<CR><LF>"); err != nil {
		return err
	}

	var data strings.Builder
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return err
		}

		if line == ".\r\n" {
			break
		}

		data.WriteString(strings.TrimPrefix(line, "."))
	}

	if s.server.enteredData != nil {
		close(s.server.enteredData)
	}

	if s.server.stallData != nil {
		<-s.server.stallData
		return nil
	}

	if s.server.rejectData {
		code := s.server.rejectDataCode
		if code == 0 {
			code = 550
		}
		message := s.server.rejectDataMessage
		if message == "" {
			message = "Message rejected"
		}
		return s.reply(code, message)
	}

	s.server.messages <- capturedMail{
		from:   s.mailFrom,
		rcptTo: append([]string(nil), s.rcptTo...),
		data:   data.String(),
	}

	if err := s.reply(250, "OK: queued"); err != nil {
		return err
	}

	if s.server.closeAfterData {
		return s.conn.Close()
	}

	return nil
}

func (s *smtpSession) reply(code int, message string) error {
	if _, err := fmt.Fprintf(s.writer, "%d %s\r\n", code, message); err != nil {
		return err
	}

	return s.writer.Flush()
}

func (s *smtpSession) replyMultiline(code int, lines []string) error {
	for i, line := range lines {
		separator := "-"
		if i == len(lines)-1 {
			separator = " "
		}

		if _, err := fmt.Fprintf(s.writer, "%d%s%s\r\n", code, separator, line); err != nil {
			return err
		}
	}

	return s.writer.Flush()
}
