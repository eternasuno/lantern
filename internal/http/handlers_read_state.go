package httpserver

import (
	"context"
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

type readStateRepository interface {
	SetRead(ctx context.Context, id string, read bool) error
	MarkIDsRead(ctx context.Context, ids []string) error
	MarkAllRead(ctx context.Context, boundary string) error
}

func handleSetRead(repo readStateRepository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req readStateRequest
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, err)

			return
		}

		if req.Read == nil {
			writeError(w, domain.NewError(domain.ErrRequestFailed, nil))

			return
		}

		if err := repo.SetRead(r.Context(), r.PathValue("id"), *req.Read); err != nil {
			writeError(w, err)

			return
		}

		writeNoContent(w)
	}
}

func handleMarkIDsRead(repo readStateRepository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req idsRequest
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, err)

			return
		}

		if req.IDs == nil {
			writeError(w, domain.NewError(domain.ErrRequestFailed, nil))

			return
		}

		if err := repo.MarkIDsRead(r.Context(), req.IDs); err != nil {
			writeError(w, err)

			return
		}

		writeNoContent(w)
	}
}

type readAllRequest struct {
	Before string `json:"before"`
}

func decodeReadAllBefore(w http.ResponseWriter, r *http.Request) (string, error) {
	var req readAllRequest
	if err := decodeStrictJSON(w, r, &req); err != nil {
		return "", err
	}

	if !domain.IsValidUUIDv7(req.Before) {
		return "", domain.NewError(domain.ErrRequestFailed, nil)
	}

	return req.Before, nil
}

func handleMarkAllRead(repo readStateRepository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		before, err := decodeReadAllBefore(w, r)
		if err != nil {
			writeError(w, err)

			return
		}

		if err := repo.MarkAllRead(r.Context(), before); err != nil {
			writeError(w, err)

			return
		}

		writeNoContent(w)
	}
}
