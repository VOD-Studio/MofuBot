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
			if want.Action != protocol.GrantsList {
				return nil, nil
			}
			return []protocol.GrantSite{{ID: "b.example", Name: "小镇广播",
				Functions: []protocol.GrantFunction{{Name: "member.kick", Title: "移出成员", Granted: true}, {Name: "post.create", Title: "发公告", Confirm: true}},
				Request:   &protocol.GrantTicket{Status: protocol.GrantPending, Functions: []string{"post.create"}, Reason: "帮忙", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}}}, nil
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
	for _, body := range []string{`{"all":true}`, `{"site":"b.example"}`, `{"site":"b.example","all":true,"functions":["x"]}`} {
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
