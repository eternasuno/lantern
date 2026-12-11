package httpserver

import (
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

type apiTokenJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type apiTokenCreateRequest struct {
	Name string `json:"name"`
}

type apiTokenCreateResponse struct {
	Item  apiTokenJSON `json:"item"`
	Token string       `json:"token"`
}

func toAPITokenJSON(token domain.APIToken) apiTokenJSON {
	return apiTokenJSON{ID: token.ID, Name: token.Name, CreatedAt: formatTimestamp(token.CreatedAt)}
}

func (s *server) handleAPITokenList(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.cfg.APITokens.List(r.Context())
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, listResponse[apiTokenJSON]{Items: mapSlice(tokens, toAPITokenJSON)})
}

func (s *server) handleAPITokenCreate(w http.ResponseWriter, r *http.Request) {
	var req apiTokenCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)

		return
	}

	name, err := domain.ValidateAPITokenName(req.Name)
	if err != nil {
		writeError(w, err)

		return
	}

	secret, hash := domain.NewAPITokenSecret()
	token := domain.APIToken{ID: domain.NewID(), Name: name, CreatedAt: s.cfg.Now()}

	created, err := s.cfg.APITokens.Create(r.Context(), token, hash)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusCreated, apiTokenCreateResponse{Item: toAPITokenJSON(created), Token: secret})
}
