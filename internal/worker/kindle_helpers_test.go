package worker

import (
	"context"
	"errors"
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
	domain.KindleSendRepository

	mu             sync.Mutex
	manualSettings *domain.Settings
	savedPages     []domain.SavedPage
	feeds          []domain.Feed
	items          map[string][]domain.FeedItem
	listErr        error
	claimErr       error
	recordErr      error
	recordFailure  int
	completeErr    error
	running        bool
	dueClaims      []domain.ClaimedKindleSend
	onGetArticle   func(ref domain.KindleArticleRef)
	onRecord       func(ctx context.Context)

	recordCalls int
	dueCalls    int
	created     []domain.KindleSendRecord
	accepted    []acceptedBook
	completed   []completedSend
}

func (r *fakeKindleSendRepository) ClaimManualSend(ctx context.Context, sendID string, now time.Time) (domain.ClaimedKindleSend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.claimErr != nil {
		return domain.ClaimedKindleSend{}, r.claimErr
	}

	settings := configuredDeliverySettings()
	if r.manualSettings != nil {
		settings = *r.manualSettings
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

func (r *fakeKindleSendRepository) ClaimDueSend(ctx context.Context, sendID string, now time.Time) (domain.ClaimedKindleSend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.dueCalls++

	if r.claimErr != nil {
		return domain.ClaimedKindleSend{}, r.claimErr
	}

	if len(r.dueClaims) == 0 {
		return domain.ClaimedKindleSend{}, nil
	}

	claim := r.dueClaims[0]
	r.dueClaims = r.dueClaims[1:]

	if !claim.Claimed {
		return claim, nil
	}

	claim.Record = domain.KindleSendRecord{
		ID:        sendID,
		Trigger:   domain.KindleTriggerScheduled,
		Status:    domain.KindleStatusRunning,
		StartedAt: now,
	}
	r.running = true
	r.created = append(r.created, claim.Record)

	return claim, nil
}

func (r *fakeKindleSendRepository) setClaimError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.claimErr = err
}

func (r *fakeKindleSendRepository) ListUnreadForKindle(ctx context.Context) ([]domain.KindleArticleRef, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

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
	r.mu.Unlock()

	if onGet != nil {
		onGet(ref)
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
	if r.onRecord != nil {
		r.onRecord(ctx)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.recordCalls++

	if err := ctx.Err(); err != nil {
		return err
	}

	if r.recordErr != nil {
		return r.recordErr
	}

	if r.recordFailure > 0 {
		r.recordFailure--

		return errors.New("record failed")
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

func (r *fakeKindleSendRepository) CompleteSend(ctx context.Context, sendID string, status domain.KindleStatus, errSummary *string, finishedAt time.Time) error {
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

	if err := ctx.Err(); err != nil {
		return err
	}

	if r.completeErr != nil {
		return r.completeErr
	}

	r.running = false

	return nil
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

func (r *fakeKindleSendRepository) recordCallsList() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.recordCalls
}
