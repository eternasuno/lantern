package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/eternasuno/lantern/internal/domain"
)

type feedJSON struct {
	ID           string            `json:"id"`
	URL          string            `json:"url"`
	Title        string            `json:"title"`
	FolderID     *string           `json:"folderId,omitempty"`
	UpdatedAt    *string           `json:"updatedAt,omitempty"`
	FailureCount int               `json:"failureCount"`
	LastError    *string           `json:"lastError,omitempty"`
	SiteURL      *string           `json:"siteUrl,omitempty"`
	IconURL      *string           `json:"iconUrl,omitempty"`
	ReaderMode   domain.ReaderMode `json:"readerMode"`
	Order        domain.SortOrder  `json:"order"`
}

func toFeedJSON(feed domain.Feed) feedJSON {
	return feedJSON{
		ID:           feed.ID,
		URL:          feed.URL.RedactedString(),
		Title:        feed.Title,
		FolderID:     feed.FolderID,
		UpdatedAt:    formatTimestampPtr(feed.UpdatedAt),
		FailureCount: feed.FailureCount,
		LastError:    feed.LastError,
		SiteURL:      feed.SiteURL,
		IconURL:      feed.IconURL,
		ReaderMode:   feed.ReaderMode,
		Order:        feed.Order,
	}
}

type feedSubscribeRequest struct {
	URL      string  `json:"url"`
	Title    *string `json:"title"`
	FolderID *string `json:"folderId"`
}

type feedReadModeRequest struct {
	ReaderMode domain.ReaderMode `json:"readerMode"`
}

type feedOrderRequest struct {
	Order domain.SortOrder `json:"order"`
}

func (s *server) handleFeedList(w http.ResponseWriter, r *http.Request) {
	feeds, err := s.cfg.Feeds.List(r.Context())
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, listResponse[feedJSON]{Items: mapSlice(feeds, toFeedJSON)})
}

func (s *server) handleFeedSubscribe(w http.ResponseWriter, r *http.Request) {
	var req feedSubscribeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)

		return
	}

	feedURL, err := domain.ParseNormalizedURL(req.URL, domain.ErrFeedUrlInvalid)
	if err != nil {
		writeError(w, err)

		return
	}

	folderID, err := normalizeFolderID(req.FolderID)
	if err != nil {
		writeError(w, err)

		return
	}

	created, err := s.createFeedSubscription(r.Context(), feedURL, req.Title, folderID)
	if err != nil {
		writeError(w, err)

		return
	}

	converted := toFeedJSON(created)

	writeJSON(w, http.StatusCreated, itemResponse[feedJSON]{Item: &converted})
}

func (s *server) createFeedSubscription(ctx context.Context, feedURL domain.NormalizedURL, rawTitle *string, folderID *string) (domain.Feed, error) {
	title := feedURL.Host()
	if rawTitle != nil && strings.TrimSpace(*rawTitle) != "" {
		title = strings.TrimSpace(*rawTitle)
	}

	created, err := s.cfg.Feeds.Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        feedURL,
		Title:      title,
		FolderID:   folderID,
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, s.cfg.Now().UTC())
	if err != nil {
		return domain.Feed{}, err
	}

	s.cfg.Refresher.Wake()

	return created, nil
}

func (s *server) handleFeedDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.Feeds.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, err)

		return
	}

	writeNoContent(w)
}

func (s *server) handleFeedRefresh(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.Feeds.RequestRefresh(r.Context(), r.PathValue("id"), s.cfg.Now().UTC()); err != nil {
		writeError(w, err)

		return
	}

	s.cfg.Refresher.Wake()

	w.WriteHeader(http.StatusAccepted)
}

func (s *server) handleFeedReaderMode(w http.ResponseWriter, r *http.Request) {
	var req feedReadModeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)

		return
	}

	if err := domain.ValidateReaderMode(req.ReaderMode); err != nil {
		writeError(w, err)

		return
	}

	if err := s.cfg.Feeds.UpdateReaderMode(r.Context(), r.PathValue("id"), req.ReaderMode); err != nil {
		writeError(w, err)

		return
	}

	writeNoContent(w)
}

func (s *server) handleFeedOrder(w http.ResponseWriter, r *http.Request) {
	var req feedOrderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)

		return
	}

	if err := domain.ValidateSortOrder(req.Order); err != nil {
		writeError(w, err)

		return
	}

	if err := s.cfg.Feeds.UpdateOrder(r.Context(), r.PathValue("id"), req.Order); err != nil {
		writeError(w, err)

		return
	}

	writeNoContent(w)
}

func (s *server) handleFeedMove(w http.ResponseWriter, r *http.Request) {
	// Decode the raw object so a missing "folderId" stays distinguishable from an
	// explicit null that moves the feed back to the top level.
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, err)

		return
	}

	value, present := raw["folderId"]
	if !present {
		writeError(w, domain.NewError(domain.ErrRequestFailed, nil))

		return
	}

	var rawFolderID *string
	if err := json.Unmarshal(value, &rawFolderID); err != nil {
		writeError(w, domain.NewError(domain.ErrRequestFailed, err))

		return
	}

	folderID, err := normalizeFolderID(rawFolderID)
	if err != nil {
		writeError(w, err)

		return
	}

	if err := s.cfg.Feeds.MoveToFolder(r.Context(), r.PathValue("id"), folderID); err != nil {
		writeError(w, err)

		return
	}

	writeNoContent(w)
}

func normalizeFolderID(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}

	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, domain.NewError(domain.ErrFolderNotFound, nil)
	}

	return &trimmed, nil
}
