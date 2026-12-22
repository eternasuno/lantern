package domain

import (
	"context"
	"time"
)

type KindleTrigger string

const (
	KindleTriggerManual    KindleTrigger = "manual"
	KindleTriggerScheduled KindleTrigger = "scheduled"
)

type KindleStatus string

const (
	KindleStatusRunning   KindleStatus = "running"
	KindleStatusSucceeded KindleStatus = "succeeded"
	KindleStatusFailed    KindleStatus = "failed"
)

// KindleLanguage is the EPUB's primary language: its dc:language, every
// document's lang, and the language of the book's fixed text.
type KindleLanguage string

const (
	KindleLanguageChinese  KindleLanguage = "zh"
	KindleLanguageEnglish  KindleLanguage = "en"
	KindleLanguageJapanese KindleLanguage = "ja"
)

// KindleDelivery is the snapshot used by the Kindle worker and mail sender.
type KindleDelivery struct {
	SMTP        SMTPSettings
	KindleEmail string
	Language    KindleLanguage
}

// ClaimedKindleSend is the atomic result of claiming a manual or scheduled send.
// ScheduleLocation is the claimed schedule's timezone and ScheduledFor the
// latest due occurrence (snapshotted at claim) for scheduled sends; both are
// nil/zero for manual sends, which carry no date.
type ClaimedKindleSend struct {
	Claimed          bool
	Record           KindleSendRecord
	Delivery         KindleDelivery
	ScheduleLocation *time.Location
	ScheduledFor     time.Time
}

type KindleSendRecord struct {
	ID           string
	Trigger      KindleTrigger
	Status       KindleStatus
	ArticleCount int
	BookCount    int
	Error        *string
	StartedAt    time.Time
	FinishedAt   *time.Time
}

type KindleArticleRef struct {
	ID          string
	IsSavedPage bool
	FolderID    *string
	FolderName  *string
}

type KindleArticle struct {
	ID          string
	IsSavedPage bool
	SourceTitle string
	SectionID   string
	Section     string
	URL         string
	Title       string
	HTMLBody    string
	PublishedAt *time.Time
}

type EPUBBook struct {
	Title        string
	Filename     string
	Data         []byte
	SavedPageIDs []string
	FeedItemIDs  []string
	ArticleCount int
}

type KindleSendRepository interface {
	RecoverRunningOnStartup(ctx context.Context, now time.Time) error
	ListRecent(ctx context.Context) ([]KindleSendRecord, error)
	ClaimManualSend(ctx context.Context, sendID string, now time.Time) (ClaimedKindleSend, error)
	ClaimDueSend(ctx context.Context, sendID string, now time.Time) (ClaimedKindleSend, error)
	ListUnreadForKindle(ctx context.Context) ([]KindleArticleRef, error)
	GetKindleArticle(ctx context.Context, ref KindleArticleRef) (*SavedPage, *Feed, *FeedItem, error)
	// RecordBookAccepted records book read marks and send counters idempotently
	// per (sendID, bookIndex) while the send is running.
	RecordBookAccepted(ctx context.Context, sendID string, bookIndex int, savedPageIDs []string, feedItemIDs []string, articleDelta int) error
	CompleteSend(ctx context.Context, sendID string, status KindleStatus, errSummary *string, finishedAt time.Time) error
}

type EPUBPacker interface {
	AddArticle(ctx context.Context, article KindleArticle) error
	Finish(ctx context.Context) (int, error)
	ReadBook(ctx context.Context, index int) (EPUBBook, error)
	Close() error
}

type EPUBBuilder interface {
	NewPacker(ctx context.Context, dateStr string, language KindleLanguage) (EPUBPacker, error)
}

type MailSender interface {
	SendEPUB(ctx context.Context, delivery KindleDelivery, book EPUBBook) error
}
