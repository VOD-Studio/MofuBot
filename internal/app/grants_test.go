package app

import (
	"context"
	"encoding/json"
	"fmt"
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
				if want.Site == "empty.example" && want.RoomID == "empty-room" {
					return []protocol.GrantSite{{ID: want.Site, Name: "没有开放功能的网站", RoomID: want.RoomID}}, nil
				}
				return []protocol.GrantSite{{
					ID: "b.example", Name: "小镇广播", RoomID: "r1", CanRelease: true, CanPause: true,
					Functions: []protocol.GrantFunction{{
						Name: "member.kick", Title: "移出成员", Granted: true, ExpiresAt: &until,
						Category: "群管理", Ask: "room_admin", Revision: "v2", Approval: true, Delegation: true,
						Delegated: true, GrantScope: "room", RoomGranted: true, Paused: true, SitePaused: true,
					}},
					Request: &protocol.GrantTicket{Status: protocol.GrantPending, Functions: []string{"post.create"}, ExpiresAt: until, RequestedBy: "阿禾", RetryAt: &until},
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
			}, {ID: "empty.example", Name: "没有开放功能的网站"}}, nil
		}
	})
	if !r.site.Hello.Grants {
		t.Fatal("设置 OnGrants 后应登记能申请权限")
	}
	base := "sites/" + r.siteID + "/grants"
	var list struct{ Sites []protocol.GrantSite }
	if code := r.admin("GET", base, nil, &list); code != http.StatusOK || len(list.Sites) != 2 || len(list.Sites[0].Functions) != 2 || list.Sites[0].Request == nil {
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
	if f := room.Functions[0]; !room.CanPause || !room.CanRelease || f.Category != "群管理" || f.Ask != "room_admin" || f.Revision != "v2" ||
		!f.Approval || !f.Delegation || !f.Delegated || f.GrantScope != "room" || !f.RoomGranted || !f.Paused || !f.SitePaused {
		t.Fatalf("应保留群里的审批、委托、授权范围和暂停信息：%+v", room)
	}
	var empty protocol.GrantSite
	if code := r.admin("GET", base+"/empty.example/rooms/empty-room", nil, &empty); code != http.StatusOK ||
		list.Sites[1].Functions == nil || len(list.Sites[1].Functions) != 0 || empty.Functions == nil || len(empty.Functions) != 0 {
		t.Fatalf("全站和群都应支持空功能清单：%d %+v %+v", code, list.Sites[1], empty)
	}
	<-asked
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
	names := make([]string, protocol.MaxGrantFunctions)
	for i := range names {
		names[i] = fmt.Sprintf("post.action%d", i)
	}
	body, err := json.Marshal(map[string][]string{"functions": names})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []protocol.GrantsAction{protocol.GrantsRelease, protocol.GrantsPause, protocol.GrantsResume} {
		for _, scope := range []struct{ path, room string }{{base + "/b.example", ""}, {roomPath + "r1", "r1"}} {
			if code := r.admin("POST", scope.path+"/"+string(action), body, nil); code != http.StatusNoContent {
				t.Fatalf("%s %s 应允许选中整个目录：%d", scope.path, action, code)
			}
			if want := <-asked; want.Action != action || want.Site != "b.example" || want.RoomID != scope.room || want.All || !slices.Equal(want.Functions, names) {
				t.Fatalf("不能改动作、操作范围或选项：%+v", want)
			}
		}
	}
	tooMany, err := json.Marshal(map[string][]string{"functions": append(names, "post.extra")})
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{`{}`, `{"functions":[]}`, `{"functions":[" "]}`, `{"all":true}`, string(tooMany)} {
		if code := r.admin("POST", roomPath+"r1/release", []byte(invalid), nil); code != http.StatusBadRequest {
			t.Errorf("%s：%d", invalid, code)
		}
	}
	if code := r.admin("POST", roomPath+"r1/withdraw", body, nil); code != http.StatusNotFound {
		t.Errorf("POST 不能撤回待审批申请：%d", code)
	}
	if len(asked) != 0 {
		t.Error("非法操作不应交给网站")
	}
	if err := r.app.Broker.FinishGrants(r.siteID, "song_1", protocol.GrantsResult{}); err == nil {
		t.Error("编号不对时应拒绝")
	}
}
