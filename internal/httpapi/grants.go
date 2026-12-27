package httpapi

import (
	"fmt"
	"net/http"

	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

// grants 让管理员查看和申请 MofuBot 在其他网站的权限，由接入的网站去办。
func (s *Server) grants() {
	do := func(w http.ResponseWriter, r *http.Request, want protocol.GrantsRequest) *protocol.GrantsResult {
		if err := want.Validate(); err != nil {
			fail(w, r, fmt.Errorf("%w: %w", site.ErrInvalid, err))
			return nil
		}
		found, err := s.Broker.Grants(r.Context(), r.PathValue("id"), want)
		if err != nil {
			fail(w, r, err)
			return nil
		}
		if found.Error != nil {
			writeError(w, http.StatusBadGateway, found.Error.Code, found.Error.Message)
			return nil
		}
		return found
	}
	s.admin("GET /v1/admin/sites/{id}/grants", func(w http.ResponseWriter, r *http.Request) {
		if found := do(w, r, protocol.GrantsRequest{Action: protocol.GrantsList}); found != nil {
			sites := found.Sites
			if sites == nil {
				sites = []protocol.GrantSite{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
		}
	})
	s.admin("POST /v1/admin/sites/{id}/grants", func(w http.ResponseWriter, r *http.Request) {
		var in protocol.GrantsRequest
		if !decode(w, r, 16<<10, &in) {
			return
		}
		in.Action = protocol.GrantsAsk
		if do(w, r, in) != nil {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	s.admin("DELETE /v1/admin/sites/{id}/grants/{peer}", func(w http.ResponseWriter, r *http.Request) {
		if do(w, r, protocol.GrantsRequest{Action: protocol.GrantsWithdraw, Site: r.PathValue("peer")}) != nil {
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
