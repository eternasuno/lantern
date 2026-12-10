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
	extracted   map[string]string
	currentURLs map[string]*domain.NormalizedURL
	saved       []savedExtraction
}

func (r *fakeFeedItemRepository) SaveExtractedContentIfEmpty(_ context.Context, id string, sourceURL domain.NormalizedURL, content string) (*domain.FeedItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.saveErr != nil {
		return nil, r.saveErr
	}

	item := &domain.FeedItem{ID: id, URL: &sourceURL}
	if currentURL, ok := r.currentURLs[id]; ok {
		item.URL = currentURL
	}

	if existing := r.extracted[id]; strings.TrimSpace(existing) != "" {
		item.ExtractedContent = &existing
	}

	if item.URL == nil || item.URL.Raw() != sourceURL.Raw() || item.ExtractedContent != nil {
		return item, nil
	}

	if r.extracted == nil {
		r.extracted = make(map[string]string)
	}

	r.extracted[id] = content
	r.saved = append(r.saved, savedExtraction{id: id, content: content})
	item.ExtractedContent = &content

	return item, nil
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
