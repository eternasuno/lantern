package domain

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	trackingQueryKeys = map[string]struct{}{
		"gclid":     {},
		"dclid":     {},
		"gbraid":    {},
		"wbraid":    {},
		"fbclid":    {},
		"msclkid":   {},
		"yclid":     {},
		"twclid":    {},
		"ttclid":    {},
		"li_fat_id": {},
		"igshid":    {},
		"mc_cid":    {},
		"mc_eid":    {},
		"_hsenc":    {},
		"_hsmi":     {},
		"mkt_tok":   {},
		"_ga":       {},
		"_gl":       {},
	}
)

func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(err)
	}

	return id.String()
}

func IDTime(s string) (time.Time, error) {
	id, err := uuid.Parse(s)
	if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		return time.Time{}, errors.New("invalid UUIDv7")
	}

	return time.Unix(id.Time().UnixTime()).UTC(), nil
}

func IsValidUUIDv7(s string) bool {
	if len(s) != 36 {
		return false
	}

	u, err := uuid.Parse(s)
	if err != nil {
		return false
	}

	return u.Version() == 7 && u.Variant() == uuid.RFC4122 && u.String() == s
}

func ParseNormalizedURL(raw string, invalidCode ErrorCode) (NormalizedURL, error) {
	parsed, host, err := parseHTTPURL(raw, invalidCode)
	if err != nil {
		return NormalizedURL{}, err
	}

	port, ok := normalizePort(parsed.Port())
	if !ok {
		return NormalizedURL{}, NewError(invalidCode, nil)
	}

	parsed.Host = buildHost(host, port, parsed.Scheme)

	return buildNormalizedURL(parsed, host), nil
}

func parseHTTPURL(raw string, invalidCode ErrorCode) (*url.URL, string, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return nil, "", NewError(invalidCode, errors.New("invalid url"))
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, "", NewError(invalidCode, errors.New("invalid url"))
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, "", NewError(invalidCode, nil)
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return nil, "", NewError(invalidCode, nil)
	}

	parsed.Scheme = scheme

	return parsed, host, nil
}

func buildNormalizedURL(parsed *url.URL, host string) NormalizedURL {
	parsed.Fragment = ""
	parsed.RawFragment = ""
	parsed.RawQuery = stripTrackingQuery(parsed.RawQuery)
	if parsed.RawQuery == "" {
		parsed.ForceQuery = false
	}

	if parsed.Path == "" {
		parsed.Path = "/"
	}

	hasCreds := parsed.User != nil
	rawURL := parsed.String()
	parsed.User = nil
	redacted := parsed.String()

	return NormalizedURL{
		raw:      rawURL,
		redacted: redacted,
		host:     host,
		hasCreds: hasCreds,
	}
}

// Origin is a comparable (scheme, host, effective port) tuple for URL origin checks.
type Origin struct {
	Scheme string
	Host   string
	Port   string
}

// OriginFromURL extracts a normalized, comparable Origin from parsed.
func OriginFromURL(parsed *url.URL) (Origin, bool) {
	if parsed == nil {
		return Origin{}, false
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if scheme == "" || host == "" {
		return Origin{}, false
	}

	port := parsed.Port()
	if port == "" {
		switch scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}

	return Origin{Scheme: scheme, Host: host, Port: port}, true
}

func SanitizeErrorText(msg string) string {
	redacted := redactEmbeddedURLs(msg)
	if whole, ok := redactWholeURL(redacted); ok {
		return whole
	}

	return redacted
}

func redactWholeURL(raw string) (string, bool) {
	if strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return "", false
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil || parsed.Host == "" {
		return "", false
	}

	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "ws", "wss":
	default:
		return "", false
	}

	schemeLen := len(parsed.Scheme)
	parsed.User = nil
	formatted := parsed.String()
	if len(formatted) >= schemeLen && strings.EqualFold(formatted[:schemeLen], raw[:schemeLen]) {
		formatted = raw[:schemeLen] + formatted[schemeLen:]
	}

	return formatted, true
}

func redactEmbeddedURLs(msg string) string {
	var builder strings.Builder
	written := 0
	pos := 0

	for pos < len(msg) {
		authStart, ok := findSchemeAuthority(msg, pos)
		if !ok {
			break
		}

		authEnd := scanAuthorityEnd(msg, authStart)
		if lastAt := strings.LastIndexByte(msg[authStart:authEnd], '@'); lastAt >= 0 {
			builder.WriteString(msg[written:authStart])
			written = authStart + lastAt + 1
		}

		pos = authEnd
	}

	if written == 0 {
		return msg
	}

	builder.WriteString(msg[written:])

	return builder.String()
}

func findSchemeAuthority(s string, from int) (int, bool) {
	pos := from
	for pos < len(s) {
		rel := strings.Index(s[pos:], "://")
		if rel < 0 {
			return 0, false
		}

		sep := pos + rel
		if matchSupportedScheme(s, sep) {
			return sep + 3, true
		}

		pos = sep + 3
	}

	return 0, false
}

func matchSupportedScheme(s string, sep int) bool {
	var start int
	switch {
	case sep >= 5 && strings.EqualFold(s[sep-5:sep], "https"):
		start = sep - 5
	case sep >= 4 && strings.EqualFold(s[sep-4:sep], "http"):
		start = sep - 4
	case sep >= 3 && strings.EqualFold(s[sep-3:sep], "wss"):
		start = sep - 3
	case sep >= 2 && strings.EqualFold(s[sep-2:sep], "ws"):
		start = sep - 2
	default:
		return false
	}

	return start == 0 || !isSchemeChar(s[start-1])
}

func isSchemeChar(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '+' || b == '-' || b == '.'
}

func scanAuthorityEnd(s string, start int) int {
	pending := len(s)
	for i := start; i < len(s); {
		delim, size := authorityStep(s, i)
		switch {
		case s[i] == '@':
			pending = len(s)
		case s[i] == ')':
			pending = min(pending, i)
		case delim:
			return min(pending, i)
		}

		i += size
	}

	return pending
}

func authorityStep(s string, i int) (delimiter bool, size int) {
	b := s[i]
	if b < utf8.RuneSelf {
		return isAuthorityDelimiter(b), 1
	}

	r, size := utf8.DecodeRuneInString(s[i:])

	return unicode.IsSpace(r), size
}

func isAuthorityDelimiter(b byte) bool {
	switch b {
	case '/', '?', '#', '"', '`', ')', ']', '>', '}', ' ', '\t', '\r', '\n', '\v', '\f':
		return true
	default:
		return false
	}
}

func normalizePort(port string) (string, bool) {
	if port == "" {
		return "", true
	}

	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", false
	}

	return strconv.FormatUint(n, 10), true
}

func buildHost(host string, port string, scheme string) string {
	if port != "" && ((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		port = ""
	}

	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	if port == "" {
		return host
	}

	return host + ":" + port
}

func stripTrackingQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}

	var builder strings.Builder
	for segment := range strings.SplitSeq(rawQuery, "&") {
		if segment == "" || isTrackingQueryKey(querySegmentKey(segment)) {
			continue
		}

		if builder.Len() > 0 {
			builder.WriteByte('&')
		}

		builder.WriteString(segment)
	}

	return builder.String()
}

func querySegmentKey(segment string) string {
	key, _, _ := strings.Cut(segment, "=")

	if decoded, unescapeErr := url.QueryUnescape(key); unescapeErr == nil {
		return decoded
	}

	return key
}

func isTrackingQueryKey(key string) bool {
	lower := strings.ToLower(key)
	if strings.HasPrefix(lower, "utm_") {
		return true
	}

	_, tracked := trackingQueryKeys[lower]

	return tracked
}
