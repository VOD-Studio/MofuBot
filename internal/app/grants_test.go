package app

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
	"github.com/VOD-Studio/mofubot/protocol"
)

// 管理员在后台查看、申请和撤回其他网站的权限，都由接入的网站去办。
func TestGrantsAtOtherSites(t *testing.T) {
	asked := make(chan protocol.GrantsRequest, 10)
	r := newChatRoom(t, func(s *shop.Shop) {
		s.OnGrants = func(_ context.Context, want protocol.GrantsRequest) ([]protocol.GrantSite, error) {
			asked <- want
			if want.Site == "closed.example" {
				return nil, &protocol.Error{Code: "peer_not_allowed", Message: "对方没有开放权限"}
			}
			until := time.Now().Add(time.Hour)
			if want.Action == protocol.GrantsRoom {
				return []protocol.GrantSite{{
					ID: "b.example", Name: "小镇广播", RoomID: "r1",
					Functions: []protocol.GrantFunction{{Name: "member.kick", Title: "移出成员", Granted: true, ExpiresAt: &until}},
					Request:   &protocol.GrantTicket{Status: protocol.GrantPending, Functions: []string{"post.create"}, ExpiresAt: until, RequestedBy: "阿禾", RetryAt: &until},
				}}, nil
			}
			if want.Action != protocol.GrantsList {
				return nil, nil
			}
			return []protocol.GrantSite{{
				ID: "b.example", Name: "小镇广播",
				Rooms:     []protocol.GrantRoom{{ID: "r1", Name: "花友群", PendingUntil: &until}},
				Functions: []protocol.GrantFunction{{Name: "member.kick", Title: "移出成员", Granted: true, Permanent: true}, {Name: "post.create", Title: "发公告", Confirm: true, SiteOnly: true}},
				Request:   &protocol.GrantTicket{Status: protocol.GrantPending, Functions: []string{"post.create"}, Reason: "帮忙", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)},
			}}, nil
		}
	})
	if !r.site.Hello.Grants {
		t.Fatal("设置 OnGrants 后应登记能申请权限")
	}
	base := "sites/" + r.siteID + "/grants"
	var list struct{ Sites []protocol.GrantSite }
	if code := r.admin("GET", base, nil, &list); code != http.StatusOK || len(list.Sites) != 1 || len(list.Sites[0].Functions) != 2 || list.Sites[0].Request == nil {
		t.Fatalf("应列出互通的网站：%d %+v", code, list)
	}
	if want := <-asked; want.Action != protocol.GrantsList || want.ID == "" {
		t.Errorf("%+v", want)
	}
	if s := list.Sites[0]; len(s.Rooms) != 1 || s.Rooms[0].ID != "r1" || s.Rooms[0].PendingUntil == nil || !s.Functions[0].Permanent || !s.Functions[1].SiteOnly {
		t.Fatalf("全站权限应带群列表、期限和范围：%+v", s)
	}
	roomPath := base + "/b.example/rooms/"
	var room protocol.GrantSite
	if code := r.admin("GET", roomPath+"r1", nil, &room); code != http.StatusOK || room.RoomID != "r1" || len(room.Functions) != 1 || room.Functions[0].ExpiresAt == nil || room.Request == nil || room.Request.RequestedBy != "阿禾" || room.Request.RetryAt == nil {
		t.Fatalf("应返回本群的实际权限和申请：%d %+v", code, room)
	}
	if want := <-asked; want.Action != protocol.GrantsRoom || want.RoomID != "r1" || want.Site != "b.example" {
		t.Fatal(want)
	}
	for _, path := range []string{roomPath + "r2", base + "/c.example/rooms/r1"} {
		if code := r.admin("GET", path, nil, nil); code != http.StatusBadGateway {
			t.Fatalf("不得显示另一个网站或群的权限：%d", code)
		}
		<-asked
	}
	if code := r.admin("DELETE", roomPath+"r1", nil, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if want := <-asked; want.Action != protocol.GrantsWithdrawRoom || want.RoomID != "r1" || want.Site != "b.example" {
		t.Fatalf("不能误撤全站：%+v", want)
	}
	if code := r.admin("POST", base, []byte(`{"site":"b.example","functions":["post.create"],"reason":"帮忙发公告"}`), nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if want := <-asked; want.Action != protocol.GrantsAsk || want.Site != "b.example" || !slices.Equal(want.Functions, []string{"post.create"}) || want.Reason != "帮忙发公告" {
		t.Errorf("%+v", want)
	}
	if code := r.admin("DELETE", base+"/b.example", nil, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if want := <-asked; want.Action != protocol.GrantsWithdraw || want.Site != "b.example" {
		t.Errorf("%+v", want)
	}
	if code := r.admin("POST", base, []byte(`{"site":"closed.example","all":true}`), nil); code != http.StatusBadGateway {
		t.Errorf("对方拒绝时应告诉管理员：%d", code)
	}
	<-asked
	for _, body := range []string{`{"site":"b.example","all":true,"room_id":"r1"}`, `{"all":true}`, `{"site":"b.example"}`, `{"site":"b.example","all":true,"functions":["x"]}`} {
		if code := r.admin("POST", base, []byte(body), nil); code != http.StatusBadRequest {
			t.Errorf("%s：%d", body, code)
		}
	}
	if len(asked) != 0 {
		t.Error("不完整的申请不应交给网站")
	}
	if err := r.app.Broker.FinishGrants(r.siteID, "song_1", protocol.GrantsResult{}); err == nil {
		t.Error("编号不对时应拒绝")
	}
}
