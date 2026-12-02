package worker

import (
	"context"
	"errors"
	"fmt"
	"github.com/eternasuno/lantern/internal/domain"
	"sync"
	"time"
)

type acceptedBook struct {
	sendID       string
	bookIndex    int
	savedPageIDs []string
	feedItemIDs  []string
	articleDelta int
}

type completedSend struct {
	sendID      string
	status      domain.KindleStatus
	errSummary  *string
	finishedAt  time.Time
	ctxErr      error
	hasDeadline bool
}

type fakeKindleSendRepository struct {
	mu              sync.Mutex
	settingsRepo    *fakeSettingRepository
	savedPages      []domain.SavedPage
	feeds           []domain.Feed
	items           map[string][]domain.FeedItem
	listErr         error
	getErr          error
	claimErr        error
	recordErr       error
	recordFailure   int
	completeErr     error
	completeFailure int
	running         bool
	beforeClaim     func()
	onList          func()
	onGetArticle    func(ref domain.KindleArticleRef)
	onRecord        func(ctx context.Context)
	onComplete      func(err error)
	afterComplete   func()

	listCalls     int
	recordCalls   int
	completeCalls int
	created       []domain.KindleSendRecord
	accepted      []acceptedBook
	completed     []completedSend
}

func (r *fakeKindleSendRepository) RecoverRunningOnStartup(ctx context.Context, now time.Time) error {
	return nil
}

func (r *fakeKindleSendRepository) ListRecent(ctx context.Context) ([]domain.KindleSendRecord, error) {
	return nil, nil
}

func (r *fakeKindleSendRepository) currentSettingsLocked() (domain.Settings, error) {
	if r.settingsRepo == nil {
		return configuredDeliverySettings(), nil
	}

	return r.settingsRepo.Get(context.Background())
}

func (r *fakeKindleSendRepository) ClaimManualSend(ctx context.Context, sendID string, now time.Time) (domain.ClaimedKindleSend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.claimErr != nil {
		return domain.ClaimedKindleSend{}, r.claimErr
	}

	settings, err := r.currentSettingsLocked()
	if err != nil {
		return domain.ClaimedKindleSend{}, err
	}

	if settings.SMTP == nil || settings.Kindle == nil {
		return domain.ClaimedKindleSend{}, domain.NewError(domain.ErrKindleNotConfigured, nil)
	}

	if r.running {
		return domain.ClaimedKindleSend{}, domain.NewError(domain.ErrKindleSendInProgress, nil)
	}

	record := domain.KindleSendRecord{
		ID:        sendID,
		Trigger:   domain.KindleTriggerManual,
		Status:    domain.KindleStatusRunning,
		StartedAt: now,
	}
	r.running = true
	r.created = append(r.created, record)

	return domain.ClaimedKindleSend{
		Claimed:  true,
		Record:   record,
		Delivery: deliverySnapshot(settings),
	}, nil
}

func deliverySnapshot(settings domain.Settings) domain.KindleDelivery {
	return domain.KindleDelivery{
		SMTP:        *settings.SMTP,
		KindleEmail: settings.Kindle.KindleEmail,
		Language:    settings.Kindle.Language,
	}
}

func (r *fakeKindleSendRepository) ClaimDueSend(ctx context.Context, sendID string, now time.Time, slotBusy bool) (domain.ClaimedKindleSend, error) {
	r.mu.Lock()
	before := r.beforeClaim
	r.mu.Unlock()

	if before != nil {
		before()
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.claimErr != nil {
		return domain.ClaimedKindleSend{}, r.claimErr
	}

	settings, err := r.currentSettingsLocked()
	if err != nil {
		return domain.ClaimedKindleSend{}, err
	}

	// The stored next send time exists only while the schedule is on.
	if settings.SMTP == nil || settings.Kindle == nil || settings.Kindle.Schedule == nil || settings.Kindle.NextSendAt == nil {
		return domain.ClaimedKindleSend{}, nil
	}

	schedule := *settings.Kindle.Schedule
	loc, err := domain.LoadKindleLocation(schedule.Timezone)
	if err != nil {
		return domain.ClaimedKindleSend{}, err
	}

	if settings.Kindle.NextSendAt.After(now) {
		return domain.ClaimedKindleSend{}, nil
	}

	// A busy slot or a persisted running row leaves the schedule due without
	// writing, so a later tick claims it.
	if slotBusy || r.running {
		return domain.ClaimedKindleSend{}, nil
	}

	record := domain.KindleSendRecord{
		ID:        sendID,
		Trigger:   domain.KindleTriggerScheduled,
		Status:    domain.KindleStatusRunning,
		StartedAt: now,
	}
	r.running = true
	r.created = append(r.created, record)
	r.storeNextSendAtLocked(domain.NextKindleOccurrence(schedule, loc, now))

	return domain.ClaimedKindleSend{
		Claimed:          true,
		Record:           record,
		Delivery:         deliverySnapshot(settings),
		ScheduleLocation: loc,
		ScheduledFor:     domain.LatestKindleOccurrence(schedule, loc, now),
	}, nil
}

// storeNextSendAtLocked advances the stored next send time on a copy of the
// Kindle settings, so readers holding the previous pointer never race with it.
func (r *fakeKindleSendRepository) storeNextSendAtLocked(next time.Time) {
	r.settingsRepo.mu.Lock()
	defer r.settingsRepo.mu.Unlock()

	updated := *r.settingsRepo.settings.Kindle
	updated.NextSendAt = &next
	r.settingsRepo.settings.Kindle = &updated
}

func (r *fakeKindleSendRepository) setClaimError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.claimErr = err
}

func (r *fakeKindleSendRepository) ListUnreadForKindle(ctx context.Context) ([]domain.KindleArticleRef, error) {
	r.mu.Lock()
	onList := r.onList
	r.mu.Unlock()

	if onList != nil {
		onList()
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.listCalls++
	if r.listErr != nil {
		return nil, r.listErr
	}

	refs := make([]domain.KindleArticleRef, 0, len(r.savedPages))
	for _, page := range r.savedPages {
		refs = append(refs, domain.KindleArticleRef{ID: page.ID, IsSavedPage: true})
	}

	for _, feed := range r.feeds {
		for _, item := range r.items[feed.ID] {
			refs = append(refs, domain.KindleArticleRef{ID: item.ID})
		}
	}

	return refs, nil
}

func (r *fakeKindleSendRepository) GetKindleArticle(ctx context.Context, ref domain.KindleArticleRef) (*domain.SavedPage, *domain.Feed, *domain.FeedItem, error) {
	r.mu.Lock()
	onGet := r.onGetArticle
	getErr := r.getErr
	r.mu.Unlock()

	if onGet != nil {
		onGet(ref)
	}

	if getErr != nil {
		return nil, nil, nil, getErr
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if ref.IsSavedPage {
		return r.findSavedPageLocked(ref.ID), nil, nil, nil
	}

	item := r.findFeedItemLocked(ref.ID)
	if item == nil {
		return nil, nil, nil, nil
	}

	feed := r.findFeedLocked(item.FeedID)
	if feed == nil {
		return nil, nil, nil, nil
	}

	return nil, feed, item, nil
}

func (r *fakeKindleSendRepository) findSavedPageLocked(id string) *domain.SavedPage {
	for i := range r.savedPages {
		if r.savedPages[i].ID == id {
			page := r.savedPages[i]

			return &page
		}
	}

	return nil
}

func (r *fakeKindleSendRepository) findFeedItemLocked(id string) *domain.FeedItem {
	for _, feedItems := range r.items {
		for i := range feedItems {
			if feedItems[i].ID == id {
				it := feedItems[i]

				return &it
			}
		}
	}

	return nil
}

func (r *fakeKindleSendRepository) findFeedLocked(id string) *domain.Feed {
	for i := range r.feeds {
		if r.feeds[i].ID == id {
			f := r.feeds[i]

			return &f
		}
	}

	return nil
}

func (r *fakeKindleSendRepository) RecordBookAccepted(ctx context.Context, sendID string, bookIndex int, savedPageIDs []string, feedItemIDs []string, articleDelta int) error {
	r.mu.Lock()
	onRecord := r.onRecord
	r.mu.Unlock()

	if onRecord != nil {
		onRecord(ctx)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.recordCalls++

	if err := ctx.Err(); err != nil {
		return err
	}

	if r.recordFailure > 0 {
		r.recordFailure--

		if r.recordErr != nil {
			return r.recordErr
		}

		return errors.New("record failed")
	}

	if r.recordErr != nil {
		return r.recordErr
	}

	// Mirrors the sqlite repository: the next book applies, a replayed book is a
	// no-op, and a skipped book is an error.
	bookCount := r.acceptedCountLocked(sendID)
	if bookIndex < bookCount {
		return nil
	}

	if bookIndex > bookCount {
		return fmt.Errorf("book index %d skips accepted book count %d", bookIndex, bookCount)
	}

	r.accepted = append(r.accepted, acceptedBook{
		sendID:       sendID,
		bookIndex:    bookIndex,
		savedPageIDs: append([]string(nil), savedPageIDs...),
		feedItemIDs:  append([]string(nil), feedItemIDs...),
		articleDelta: articleDelta,
	})

	return nil
}

func (r *fakeKindleSendRepository) acceptedCountLocked(sendID string) int {
	count := 0

	for _, book := range r.accepted {
		if book.sendID == sendID {
			count++
		}
	}

	return count
}

func (r *fakeKindleSendRepository) CompleteSend(ctx context.Context, sendID string, status domain.KindleStatus, errSummary *string, finishedAt time.Time) error {
	hook, onComplete, err := r.completeLocked(ctx, sendID, status, errSummary, finishedAt)
	if onComplete != nil {
		onComplete(err)
	}

	if err != nil {
		return err
	}

	// The terminal status is committed here; the hook pauses the caller before
	// it can release its in-process slot.
	if hook != nil {
		hook()
	}

	return nil
}

func (r *fakeKindleSendRepository) completeLocked(ctx context.Context, sendID string, status domain.KindleStatus, errSummary *string, finishedAt time.Time) (func(), func(error), error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, hasDeadline := ctx.Deadline()
	r.completed = append(r.completed, completedSend{
		sendID:      sendID,
		status:      status,
		errSummary:  errSummary,
		finishedAt:  finishedAt,
		ctxErr:      ctx.Err(),
		hasDeadline: hasDeadline,
	})

	r.completeCalls++

	if err := ctx.Err(); err != nil {
		return nil, r.onComplete, err
	}

	if r.completeFailure > 0 {
		r.completeFailure--

		return nil, r.onComplete, errors.New("transient complete failure")
	}

	if r.completeErr != nil {
		return nil, r.onComplete, r.completeErr
	}

	r.running = false

	return r.afterComplete, r.onComplete, nil
}

// hasRunningRow reports whether a send is persisted as running.
func (r *fakeKindleSendRepository) hasRunningRow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.running
}

func (r *fakeKindleSendRepository) createdList() []domain.KindleSendRecord {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]domain.KindleSendRecord(nil), r.created...)
}

func (r *fakeKindleSendRepository) acceptedList() []acceptedBook {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]acceptedBook(nil), r.accepted...)
}

func (r *fakeKindleSendRepository) completedList() []completedSend {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]completedSend(nil), r.completed...)
}

func (r *fakeKindleSendRepository) completeCallsList() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.completeCalls
}

func (r *fakeKindleSendRepository) recordCallsList() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.recordCalls
}
