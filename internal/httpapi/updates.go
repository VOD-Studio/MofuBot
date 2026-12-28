package httpapi

import (
	"errors"
	"net/http"

	"github.com/VOD-Studio/mofubot/internal/updates"
)

func (s *Server) updateRoutes() {
	s.admin("GET /v1/admin/updates", func(w http.ResponseWriter, r *http.Request) {
		if s.Releases == nil {
			writeJSON(w, http.StatusOK, updates.Overview{Current: s.Version})
			return
		}
		writeJSON(w, http.StatusOK, s.Releases.Overview(r.Context(), false))
	})
	s.admin("POST /v1/admin/updates/check", func(w http.ResponseWriter, r *http.Request) {
		if s.Releases == nil {
			writeJSON(w, http.StatusOK, updates.Overview{Current: s.Version})
			return
		}
		writeJSON(w, http.StatusOK, s.Releases.Overview(r.Context(), true))
	})
	s.admin("GET /v1/admin/updates/status", func(w http.ResponseWriter, r *http.Request) {
		if s.Releases == nil {
			writeJSON(w, http.StatusOK, updates.UpdaterInfo{})
			return
		}
		writeJSON(w, http.StatusOK, s.Releases.UpdaterStatus(r.Context()))
	})
	s.admin("POST /v1/admin/updates/apply", func(w http.ResponseWriter, r *http.Request) {
		if s.Releases == nil {
			writeError(w, http.StatusNotImplemented, "no_updater", updates.ErrNoUpdater.Error())
			return
		}
		var in struct {
			Version string `json:"version"`
		}
		if !decode(w, r, 4<<10, &in) {
			return
		}
		st, err := s.Releases.Apply(r.Context(), in.Version)
		switch {
		case err == nil:
			writeJSON(w, http.StatusAccepted, st)
		case errors.Is(err, updates.ErrNoUpdater):
			writeError(w, http.StatusNotImplemented, "no_updater", err.Error())
		case errors.Is(err, updates.ErrInvalidTarget):
			writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		case errors.Is(err, updates.ErrUpdateBusy):
			writeError(w, http.StatusConflict, "update_busy", err.Error())
		default:
			writeError(w, http.StatusBadGateway, "updater_error", err.Error())
		}
	})
}
