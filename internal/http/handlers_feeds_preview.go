package httpserver

import (
	"context"
	"net/http"
	"strings"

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

type feedRequest struct {
	URL string `json:"url"`
}

func (s *server) handleFeedPreview(w http.ResponseWriter, r *http.Request) {
	var req feedRequest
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

	title := strings.TrimSpace(parsed.Title)
	if title == "" {
		title = feedURL.Host()
	}

	return feedPreviewJSON{
		URL:         feedURL.RedactedString(),
		Title:       title,
		Description: parsed.Description,
		Titles:      titles,
	}, nil
}

func (s *server) fetchAndParseFeed(ctx context.Context, feedURL domain.NormalizedURL) (domain.ParsedFeed, error) {
	if !s.fetchSem.tryAcquire() {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrTooManyRequests, nil)
	}

	defer s.fetchSem.release()

	fetchCtx, cancel := s.withForegroundFetchTimeout(ctx)
	defer cancel()

	body, finalURL, err := s.cfg.FeedFetcher.FetchFeed(fetchCtx, feedURL)
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	return s.cfg.FeedParser.ParseFeed(body, finalURL)
}
