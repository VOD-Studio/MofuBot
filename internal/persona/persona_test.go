package persona

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/store"
)

func TestConversationFieldLimits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		field func(*Persona) *string
	}{
		{"perspective", 1000, func(p *Persona) *string { return &p.Perspective }},
		{"humor", 500, func(p *Persona) *string { return &p.Humor }},
		{"familiarity", 500, func(p *Persona) *string { return &p.Familiarity }},
		{"eager", 500, func(p *Persona) *string { return &p.Participation.Eager }},
		{"selective", 500, func(p *Persona) *string { return &p.Participation.Selective }},
		{"listen", 500, func(p *Persona) *string { return &p.Participation.Listen }},
		{"avoid", 500, func(p *Persona) *string { return &p.Participation.Avoid }},
		{"interests", 1000, func(p *Persona) *string { return &p.Interests }},
		{"reactions", 2000, func(p *Persona) *string { return &p.Reactions }},
		{"examples", 4000, func(p *Persona) *string { return &p.Examples }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Persona{Name: "阿满"}
			field := tc.field(&p)
			*field = strings.Repeat("星", tc.limit-1) + "🌟"
			if err := p.Validate(); err != nil {
				t.Fatalf("恰好 %d 个字应该通过：%v", tc.limit, err)
			}
			*field += "星"
			if err := p.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("超过 %d 个字应该拒绝：%v", tc.limit, err)
			}
		})
	}
}

func TestSaveAndClearConversationFields(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	service := NewService(db)
	const legacy = `{"id":"old","name":"阿满","identity":"不爱抢话","style":"话短","greeting":"在。"}`
	if _, err := db.Write.ExecContext(ctx, `INSERT INTO personas (id, data, created_at, updated_at) VALUES ('old', ?, 0, 0)`, legacy); err != nil {
		t.Fatal(err)
	}
	check := func(want [6]string, participation Participation) {
		t.Helper()
		p, err := service.Get(ctx, "old")
		if err != nil {
			t.Fatal(err)
		}
		if got := [6]string{p.Interests, p.Reactions, p.Examples, p.Perspective, p.Humor, p.Familiarity}; got != want || p.Identity != "不爱抢话" {
			t.Fatalf("读出身份 %q 和对话资料 %q，期望保留身份和 %q", p.Identity, got, want)
		}
		if p.Participation != participation {
			t.Fatalf("期望群聊偏好 %+v，读到 %+v", participation, p.Participation)
		}
	}
	check([6]string{}, Participation{})

	const fields = `{"id":"old","name":"阿满","identity":"不爱抢话","style":"话短","greeting":"在。","interests":"看雨","reactions":"说错了就改","examples":"群友：在吗？\n阿满：在。","perspective":"留心反差","humor":"小事大办","familiarity":"熟了会记得问后续","participation":{"eager":"相机","listen":"购物"}}`
	var edited Persona
	if err := json.Unmarshal([]byte(fields), &edited); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(ctx, edited); err != nil {
		t.Fatal(err)
	}
	check([6]string{"看雨", "说错了就改", "群友：在吗？\n阿满：在。", "留心反差", "小事大办", "熟了会记得问后续"}, Participation{Eager: "相机", Listen: "购物"})

	edited.Interests, edited.Reactions, edited.Examples = "", "", ""
	edited.Perspective, edited.Participation = "", Participation{}
	edited.Humor, edited.Familiarity = "", ""
	if _, err := service.Save(ctx, edited); err != nil {
		t.Fatal(err)
	}
	check([6]string{}, Participation{})
}
