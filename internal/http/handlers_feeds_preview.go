package httpserver

import (
	"context"
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

const maxPreviewTitles = 3

type feedPreviewJSON struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description *string  `json:"description,omitempty"`
	Titles      []string `json:"titles"`
}

type feedPreviewResponse struct {
	Preview feedPreviewJSON `json:"preview"`
}

func (s *server) handleFeedPreview(w http.ResponseWriter, r *http.Request) {
	var req urlRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)

		return
	}

	preview, err := s.fetchFeedPreview(r.Context(), req.URL)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, feedPreviewResponse{Preview: preview})
}

func (s *server) fetchFeedPreview(ctx context.Context, rawURL string) (feedPreviewJSON, error) {
	feedURL, err := domain.ParseNormalizedURL(rawURL, domain.ErrFeedUrlInvalid)
	if err != nil {
		return feedPreviewJSON{}, err
	}

	parsed, err := s.fetchAndParseFeed(ctx, feedURL)
	if err != nil {
		return feedPreviewJSON{}, err
	}

	titles := make([]string, 0, maxPreviewTitles)
	for _, entry := range parsed.Entries {
		if len(titles) == maxPreviewTitles {
			break
		}

		titles = append(titles, entry.Title)
	}

	return feedPreviewJSON{
		URL:         feedURL.RedactedString(),
		Title:       parsed.Title,
		Description: parsed.Description,
		Titles:      titles,
	}, nil
}

func (s *server) fetchAndParseFeed(ctx context.Context, feedURL domain.NormalizedURL) (domain.ParsedFeed, error) {
	if !s.fetchSem.tryAcquire() {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrTooManyRequests, nil)
	}

	defer s.fetchSem.release()

	fetchCtx, cancel := context.WithTimeout(ctx, foregroundFetchTimeout)
	defer cancel()

	result, err := s.cfg.FeedFetcher.FetchFeed(fetchCtx, feedURL, domain.FeedValidators{})
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	return s.cfg.FeedParser.ParseFeed(result.Body, result.FinalURL)
}
