package httpserver

import (
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

type folderJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func toFolderJSON(folder domain.Folder) folderJSON {
	return folderJSON{ID: folder.ID, Name: folder.Name}
}

type folderRequest struct {
	Name string `json:"name"`
}

func (s *server) handleFolderCreate(w http.ResponseWriter, r *http.Request) {
	name, err := decodeFolderName(w, r)
	if err != nil {
		writeError(w, err)

		return
	}

	created, err := s.cfg.Folders.Create(r.Context(), domain.NewID(), name)
	if err != nil {
		writeError(w, err)

		return
	}

	converted := toFolderJSON(created)

	writeJSON(w, http.StatusCreated, itemResponse[folderJSON]{Item: &converted})
}

func (s *server) handleFolderRename(w http.ResponseWriter, r *http.Request) {
	name, err := decodeFolderName(w, r)
	if err != nil {
		writeError(w, err)

		return
	}

	writeMutationResult(w, s.cfg.Folders.Rename(r.Context(), r.PathValue("id"), name))
}

func decodeFolderName(w http.ResponseWriter, r *http.Request) (string, error) {
	var req folderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return "", err
	}

	return domain.ValidateFolderName(req.Name)
}

func (s *server) handleFolderItemSnapshot(w http.ResponseWriter, r *http.Request) {
	params, err := parseSnapshotParams(r)
	if err != nil {
		writeError(w, err)

		return
	}

	groups, err := s.cfg.FeedItems.SnapshotByFolder(r.Context(), r.PathValue("id"), params)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, toFeedItemSnapshot(groups, params.Boundary))
}
