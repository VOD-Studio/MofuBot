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
		for i := range found.Sites {
			if found.Sites[i].Functions == nil {
				found.Sites[i].Functions = []protocol.GrantFunction{}
			}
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
	const peerPath = "/v1/admin/sites/{id}/grants/{peer}"
	const roomPath = peerPath + "/rooms/{room}"
	for _, action := range []protocol.GrantsAction{protocol.GrantsRelease, protocol.GrantsPause, protocol.GrantsResume} {
		update := func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Functions []string `json:"functions"`
			}
			if !decode(w, r, 16<<10, &in) {
				return
			}
			want := protocol.GrantsRequest{Action: action, Site: r.PathValue("peer"), RoomID: r.PathValue("room"), Functions: in.Functions}
			if do(w, r, want) != nil {
				w.WriteHeader(http.StatusNoContent)
			}
		}
		s.admin("POST "+peerPath+"/"+string(action), update)
		s.admin("POST "+roomPath+"/"+string(action), update)
	}
	s.admin("GET "+roomPath, func(w http.ResponseWriter, r *http.Request) {
		want := protocol.GrantsRequest{Action: protocol.GrantsRoom, Site: r.PathValue("peer"), RoomID: r.PathValue("room")}
		found := do(w, r, want)
		if found == nil {
			return
		}
		if len(found.Sites) != 1 || found.Sites[0].ID != want.Site || found.Sites[0].RoomID != want.RoomID {
			const wrongScope = "wrong_scope"
			writeError(w, http.StatusBadGateway, wrongScope, "网站返回的权限与所选聊天室不符")
			return
		}
		writeJSON(w, http.StatusOK, found.Sites[0])
	})
	s.admin("DELETE "+roomPath, func(w http.ResponseWriter, r *http.Request) {
		if do(w, r, protocol.GrantsRequest{Action: protocol.GrantsWithdrawRoom, Site: r.PathValue("peer"), RoomID: r.PathValue("room")}) != nil {
			w.WriteHeader(http.StatusNoContent)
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
	s.admin("DELETE "+peerPath, func(w http.ResponseWriter, r *http.Request) {
		if do(w, r, protocol.GrantsRequest{Action: protocol.GrantsWithdraw, Site: r.PathValue("peer")}) != nil {
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
