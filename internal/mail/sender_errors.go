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
	if summary, ok := authFailureSummary(step, err); ok {
		return fmt.Errorf("send kindle epub: %s: %s", step, summary)
	}

	return fmt.Errorf("send kindle epub: %s: %s", step, classifyNonAuthError(err))
}

func authFailureSummary(step string, err error) (string, bool) {
	if isGoMailAuthError(err) {
		if code := validSMTPCode(smtpErrorCode(err)); code > 0 {
			return fmt.Sprintf("smtp authentication failed (%d)", code), true
		}

		return "smtp authentication failed", true
	}

	if code := smtpAuthStatusCode(step, err); code > 0 {
		return fmt.Sprintf("smtp authentication failed (%d)", code), true
	}

	return "", false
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

func smtpErrorCode(err error) int {
	var tpErr *textproto.Error
	if errors.As(err, &tpErr) {
		return tpErr.Code
	}

	var sendErr *gomail.SendError
	if errors.As(err, &sendErr) {
		return sendErr.ErrorCode()
	}

	return 0
}

func smtpAuthStatusCode(step string, err error) int {
	code := validSMTPCode(smtpErrorCode(err))
	if code == 0 {
		return 0
	}

	// 454 during STARTTLS means "TLS not available", not an auth failure.
	if code == 454 && step == dialStep {
		return 0
	}

	if isAuthStatusCode(code) {
		return code
	}

	return 0
}

func isAuthStatusCode(code int) bool {
	switch code {
	case 454, 530, 534, 535, 538:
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

func classifyNonAuthError(err error) string {
	if label, ok := classifyLocalOrContextError(err); ok {
		return label
	}

	if label, ok := classifyTransportError(err); ok {
		return label
	}

	if label, ok := classifySMTPReplyError(err); ok {
		return label
	}

	return "smtp failure"
}

func classifyLocalOrContextError(err error) (string, bool) {
	switch {
	case errors.Is(err, errSMTPReplyTooLarge):
		return "smtp reply exceeded limit", true
	case errors.Is(err, errInvalidAddress):
		return "invalid email address", true
	case errors.Is(err, context.DeadlineExceeded):
		return "smtp timeout", true
	case errors.Is(err, context.Canceled):
		return "smtp canceled", true
	default:
		return "", false
	}
}

func classifyTransportError(err error) (string, bool) {
	if isTLSFailure(err) {
		return "tls error", true
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return "network timeout", true
		}

		return "network error", true
	}

	if errors.Is(err, gomail.ErrNoActiveConnection) ||
		errors.Is(err, gomail.ErrDeadlineExtendFailed) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return "connection closed", true
	}

	return "", false
}

func classifySMTPReplyError(err error) (string, bool) {
	var sendErr *gomail.SendError
	if errors.As(err, &sendErr) {
		label := sendReasonCategory(sendErr.Reason)
		if code := validSMTPCode(sendErr.ErrorCode()); code > 0 {
			return fmt.Sprintf("%s (%d)", label, code), true
		}

		return label, true
	}

	var tpErr *textproto.Error
	if errors.As(err, &tpErr) {
		if code := validSMTPCode(tpErr.Code); code > 0 {
			return fmt.Sprintf("smtp server error (%d)", code), true
		}

		return "smtp server error", true
	}

	return "", false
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
