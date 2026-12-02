package mail

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

type capturedMail struct {
	from   string
	rcptTo []string
	data   string
}

type parsedMail struct {
	subject        string
	from           string
	to             string
	attachmentName string
	attachmentType string
	attachment     []byte
}

func assertEPUBDelivery(
	t *testing.T,
	message capturedMail,
	delivery domain.KindleDelivery,
	book domain.EPUBBook,
	subject string,
) {
	t.Helper()

	if want := "<" + delivery.SMTP.SenderEmail + ">"; message.from != want {
		t.Errorf("MAIL FROM = %q, want %q", message.from, want)
	}

	if want := "<" + delivery.KindleEmail + ">"; len(message.rcptTo) != 1 || message.rcptTo[0] != want {
		t.Errorf("RCPT TO = %v, want [%q]", message.rcptTo, want)
	}

	parsed := parseMail(t, message.data)
	if parsed.subject != subject {
		t.Errorf("Subject = %q, want %q", parsed.subject, subject)
	}

	if parsed.from != delivery.SMTP.SenderEmail {
		t.Errorf("From = %q, want %q", parsed.from, delivery.SMTP.SenderEmail)
	}

	if parsed.to != delivery.KindleEmail {
		t.Errorf("To = %q, want %q", parsed.to, delivery.KindleEmail)
	}

	if want := string(epubContentType); parsed.attachmentType != want {
		t.Errorf("attachment content type = %q, want %q", parsed.attachmentType, want)
	}

	if parsed.attachmentName != book.Filename {
		t.Errorf("attachment filename = %q, want %q", parsed.attachmentName, book.Filename)
	}

	if !bytes.Equal(parsed.attachment, book.Data) {
		t.Errorf("attachment data = %q, want %q", parsed.attachment, book.Data)
	}
}

func parseMail(t *testing.T, raw string) parsedMail {
	t.Helper()

	message, err := netmail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read message: %v", err)
	}

	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}

	from, err := netmail.ParseAddress(message.Header.Get("From"))
	if err != nil {
		t.Fatalf("parse From header: %v", err)
	}

	to, err := netmail.ParseAddress(message.Header.Get("To"))
	if err != nil {
		t.Fatalf("parse To header: %v", err)
	}

	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse Content-Type header: %v", err)
	}

	if mediaType != "multipart/mixed" {
		t.Fatalf("Content-Type = %q, want multipart/mixed", mediaType)
	}

	parts := multipart.NewReader(message.Body, params["boundary"])
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatalf("read mime part: %v", err)
		}

		partType, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("parse part Content-Type: %v", err)
		}

		if partType != string(epubContentType) {
			continue
		}

		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil {
			t.Fatalf("parse Content-Disposition: %v", err)
		}

		data, err := decodePart(part)
		if err != nil {
			t.Fatalf("decode attachment: %v", err)
		}

		return parsedMail{
			subject:        subject,
			from:           from.Address,
			to:             to.Address,
			attachmentName: disposition["filename"],
			attachmentType: partType,
			attachment:     data,
		}
	}

	t.Fatalf("no %s attachment found in message", epubContentType)
	return parsedMail{}
}

func decodePart(part *multipart.Part) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(part.Header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		return io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
	case "quoted-printable":
		return io.ReadAll(quotedprintable.NewReader(part))
	default:
		return io.ReadAll(part)
	}
}

func kindleDelivery(security domain.SMTPSecurity, user, password string) domain.KindleDelivery {
	delivery := domain.KindleDelivery{
		SMTP: domain.SMTPSettings{
			SenderEmail: "sender@example.com",
			Host:        "127.0.0.1",
			Port:        2525,
			Security:    security,
		},
		KindleEmail: "reader@kindle.com",
	}

	if user != "" {
		delivery.SMTP.User = &user
		delivery.SMTP.Password = &password
	}

	return delivery
}

func newTestTLSConfigs(t *testing.T) (*tls.Config, *tls.Config) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}

	certificateTime := time.Date(2026, time.November, 19, 0, 0, 0, 0, time.UTC)
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    certificateTime.Add(-time.Hour),
		NotAfter:     certificateTime.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(parsed)

	serverTLS := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
	clientTLS := &tls.Config{
		RootCAs:    roots,
		Time:       func() time.Time { return certificateTime },
		ServerName: "127.0.0.1",
		MinVersion: tls.VersionTLS12,
	}

	return serverTLS, clientTLS
}
