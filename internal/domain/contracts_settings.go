package domain

import (
	"context"
	"time"
)

type SMTPSecurity string

const (
	SMTPSecurityTLS      SMTPSecurity = "tls"
	SMTPSecuritySTARTTLS SMTPSecurity = "starttls"
)

// BrowserlessSettings configures the Browserless /unblock fallback used when a
// direct webpage fetch fails. URL is the service base URL without query.
type BrowserlessSettings struct {
	URL              string
	Token            *string // nil/blank on update = keep stored token
	ResidentialProxy bool
}

type SMTPSettings struct {
	SenderEmail string
	Host        string
	Port        int
	Security    SMTPSecurity
	User        *string
	Password    *string // nil/blank on update = keep stored password
}

type KindleSchedule struct {
	Hour     int
	Minute   int
	Timezone string // IANA name
}

type KindleSettings struct {
	KindleEmail string
	Language    KindleLanguage
	Schedule    *KindleSchedule // nil = scheduled sending off
	NextSendAt  *time.Time      // read-only, from kindle_schedule; nil when Schedule is nil; ignored by UpdateKindle
}

type Settings struct {
	Retention   int
	Browserless *BrowserlessSettings // nil unless browserless_url non-NULL
	SMTP        *SMTPSettings        // nil unless sender_email, smtp_host, smtp_port, smtp_security all non-NULL
	Kindle      *KindleSettings      // nil unless kindle_email non-NULL (independent of SMTP)
}

type SettingRepository interface {
	Get(ctx context.Context) (Settings, error)
	UpdateRetention(ctx context.Context, retention int) error
	UpdateBrowserless(ctx context.Context, browserless BrowserlessSettings) error
	DeleteBrowserlessToken(ctx context.Context) error
	DeleteBrowserless(ctx context.Context) error
	UpdateSMTP(ctx context.Context, smtp SMTPSettings) error
	DeleteSMTPPassword(ctx context.Context) error
	DeleteSMTP(ctx context.Context) error
	UpdateKindle(ctx context.Context, kindle KindleSettings, now time.Time) error
}
