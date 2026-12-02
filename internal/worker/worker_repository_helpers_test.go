package worker

import (
	"context"
	"strings"
	"sync"

	"github.com/eternasuno/lantern/internal/domain"
)

type savedExtraction struct {
	id      string
	content string
}

type fakeFeedItemRepository struct {
	domain.FeedItemRepository

	mu      sync.Mutex
	saveErr error
	// extracted holds the content already persisted per item ID; a non-blank
	// entry is a winner that SaveExtractedContentIfEmpty must preserve.
	extracted map[string]string
	saved     []savedExtraction
}

// SaveExtractedContentIfEmpty mirrors the repository contract: the first
// non-blank content wins and later writers receive it.
func (r *fakeFeedItemRepository) SaveExtractedContentIfEmpty(ctx context.Context, id string, content string) (*domain.FeedItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.saveErr != nil {
		return nil, r.saveErr
	}

	if existing := r.extracted[id]; strings.TrimSpace(existing) != "" {
		return &domain.FeedItem{ID: id, ExtractedContent: &existing}, nil
	}

	if r.extracted == nil {
		r.extracted = make(map[string]string)
	}

	r.extracted[id] = content
	r.saved = append(r.saved, savedExtraction{id: id, content: content})

	stored := content

	return &domain.FeedItem{ID: id, ExtractedContent: &stored}, nil
}

func (r *fakeFeedItemRepository) extractedFor(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.extracted[id]
}

func (r *fakeFeedItemRepository) savedList() []savedExtraction {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]savedExtraction(nil), r.saved...)
}
