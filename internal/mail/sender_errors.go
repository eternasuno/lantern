package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"

	gomail "github.com/wneessen/go-mail"
)

func sanitizedError(step string, err error) error {
	var tpErr *textproto.Error
	var sendErr *gomail.SendError
	errors.As(err, &tpErr)
	errors.As(err, &sendErr)

	var code int
	if tpErr != nil {
		code = tpErr.Code
	} else {
		code = sendErr.ErrorCode()
	}

	code = validSMTPCode(code)
	summary := "smtp authentication failed"
	if isGoMailAuthError(err) || isAuthStatusCode(step, code) {
		summary = smtpSummaryWithCode(summary, code)
	} else {
		summary = classifyNonAuthError(err, sendErr, tpErr, code)
	}

	return fmt.Errorf("send kindle epub: %s: %s", step, summary)
}

func isGoMailAuthError(err error) bool {
	for _, target := range authSentinelErrors {
		if errors.Is(err, target) {
			return true
		}
	}

	msg := err.Error()
	return strings.HasPrefix(msg, "SMTP AUTH failed:") ||
		msg == "server does not support SMTP AUTH" ||
		strings.HasPrefix(msg, "unsupported SMTP AUTH type ")
}

func isAuthStatusCode(step string, code int) bool {
	switch code {
	case 454:
		// At dial time, a bare 454 indicates STARTTLS is unavailable.
		return step != dialStep
	case 530, 534, 535, 538:
		return true
	default:
		return false
	}
}

func validSMTPCode(code int) int {
	if code >= minValidSMTPCode && code <= maxValidSMTPCode {
		return code
	}

	return 0
}

func smtpSummaryWithCode(summary string, code int) string {
	if code > 0 {
		return fmt.Sprintf("%s (%d)", summary, code)
	}

	return summary
}

func classifyNonAuthError(err error, sendErr *gomail.SendError, tpErr *textproto.Error, code int) string {
	var netErr net.Error

	switch {
	case errors.Is(err, errSMTPReplyTooLarge):
		return "smtp reply exceeded limit"
	case errors.Is(err, errInvalidAddress):
		return "invalid email address"
	case errors.Is(err, context.DeadlineExceeded):
		return "smtp timeout"
	case errors.Is(err, context.Canceled):
		return "smtp canceled"
	case isTLSFailure(err):
		return "tls error"
	case errors.As(err, &netErr):
		if netErr.Timeout() {
			return "network timeout"
		}

		return "network error"
	case errors.Is(err, gomail.ErrNoActiveConnection), errors.Is(err, gomail.ErrDeadlineExtendFailed),
		errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection closed"
	case sendErr != nil:
		return smtpSummaryWithCode(sendReasonCategory(sendErr.Reason), code)
	case tpErr != nil:
		return smtpSummaryWithCode("smtp server error", code)
	default:
		return "smtp failure"
	}
}

func sendReasonCategory(reason gomail.SendErrReason) string {
	switch reason {
	case gomail.ErrGetSender, gomail.ErrGetRcpts:
		return "invalid email address"
	case gomail.ErrSMTPMailFrom:
		return "smtp sender rejected"
	case gomail.ErrSMTPRcptTo:
		return "smtp recipient rejected"
	case gomail.ErrSMTPData, gomail.ErrSMTPDataClose:
		return "smtp data rejected"
	case gomail.ErrWriteContent:
		return "smtp write failed"
	case gomail.ErrSMTPReset:
		return "smtp reset failed"
	case gomail.ErrConnCheck:
		return "smtp connection check failed"
	case gomail.ErrNoUnencoded:
		return "smtp 8bitmime unsupported"
	default:
		return "smtp send failed"
	}
}

func isTLSFailure(err error) bool {
	var certVerifyErr *tls.CertificateVerificationError
	var recordHeaderErr tls.RecordHeaderError
	var certInvalidErr x509.CertificateInvalidError
	var unknownAuthErr x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError

	return errors.As(err, &certVerifyErr) ||
		errors.As(err, &recordHeaderErr) ||
		errors.As(err, &certInvalidErr) ||
		errors.As(err, &unknownAuthErr) ||
		errors.As(err, &hostnameErr)
}
