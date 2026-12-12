package httpserver

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/eternasuno/lantern/internal/domain"
)

func parseStrictQuery(r *http.Request, allowedKeys ...string) (url.Values, error) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, domain.NewError(domain.ErrRequestFailed, err)
	}

	for key, entries := range values {
		if len(entries) != 1 || !slices.Contains(allowedKeys, key) {
			return nil, domain.NewError(domain.ErrRequestFailed, nil)
		}
	}

	return values, nil
}

func parseUnreadFlag(values url.Values) (bool, error) {
	if !values.Has("unread") {
		return false, nil
	}

	switch strings.ToLower(strings.TrimSpace(values.Get("unread"))) {
	case "", "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	default:
		return false, domain.NewError(domain.ErrRequestFailed, nil)
	}
}

func parseSnapshotParams(r *http.Request) (domain.SnapshotParams, error) {
	query, err := parseStrictQuery(r, "unread", "keep")
	if err != nil {
		return domain.SnapshotParams{}, err
	}

	unread, keep, err := parseSnapshotFilter(query)
	if err != nil {
		return domain.SnapshotParams{}, err
	}

	return domain.NewSnapshotParams(unread, keep), nil
}

// parseSnapshotFilter reads `unread` and `keep`, an id the unread filter must not drop; `keep`
// is only valid together with `unread`.
func parseSnapshotFilter(query url.Values) (bool, string, error) {
	unread, err := parseUnreadFlag(query)
	if err != nil {
		return false, "", err
	}

	if !query.Has("keep") {
		return unread, "", nil
	}

	keep := query.Get("keep")
	if !unread || !domain.IsValidUUIDv7(keep) {
		return false, "", domain.NewError(domain.ErrRequestFailed, nil)
	}

	return unread, keep, nil
}

func handleList[Item, JSON any](list func(context.Context) ([]Item, error), convert func(Item) JSON) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := list(r.Context())
		if err != nil {
			writeError(w, err)

			return
		}

		writeJSON(w, http.StatusOK, listResponse[JSON]{Items: mapSlice(items, convert)})
	}
}

func handleBatch[Item, JSON any](getByIDs func(context.Context, []string) ([]Item, error), convert func(Item) JSON) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ids, err := parseBatchIDs(r)
		if err != nil {
			writeError(w, err)

			return
		}

		items, err := getByIDs(r.Context(), ids)
		if err != nil {
			writeError(w, err)

			return
		}

		writeJSON(w, http.StatusOK, listResponse[JSON]{Items: mapSlice(items, convert)})
	}
}

func parseBatchIDs(r *http.Request) ([]string, error) {
	query, err := parseStrictQuery(r, "ids")
	if err != nil {
		return nil, err
	}

	ids := strings.SplitN(query.Get("ids"), ",", domain.MaxBatchIDs+1)
	if err := domain.ValidateBatchIDs(ids); err != nil {
		return nil, err
	}

	return ids, nil
}
