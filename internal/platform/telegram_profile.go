package platform

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

const (
	// tendEvery 是没有人提醒时多久看一遍资料和菜单。
	tendEvery = 50 * time.Second
	// dressAgain 是资料没有换成功后多久再试，Telegram 对改名和换头像限制得很严。
	dressAgain = 10 * time.Minute
)

// refresh 见 refresher。
func (t *telegram) refresh() {
	select {
	case t.poke <- struct{}{}:
	default: // 已经提醒过，还没有开始看
	}
}

// tend 让 Telegram 上的资料和命令菜单跟着后台，直到 ctx 取消。它们出错不影响收发消息。
func (t *telegram) tend(ctx context.Context, h host) {
	t.meet(ctx, h)
	dress, menu := t.dress(h), t.menu(h)
	for ctx.Err() == nil {
		dress(ctx)
		menu(ctx)
		timer := time.NewTimer(tendEvery)
		select {
		case <-ctx.Done():
		case <-t.poke:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// change 更新后台看到的资料。
func (t *telegram) change(f func(*Bot)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f(&t.bot)
	if t.show != nil {
		t.show(t.bot)
	}
}

// meet 读出 Telegram 上现在的资料。
func (t *telegram) meet(ctx context.Context, h host) {
	var about struct {
		Text string `json:"short_description"`
	}
	var photos struct {
		Photos [][]tgFile `json:"photos"`
	}
	var own []tgCommand
	t.mu.Lock()
	me := t.me
	t.show = h.bot
	t.mu.Unlock()
	if err := errors.Join(
		t.call(ctx, "getMyShortDescription", struct{}{}, &about),
		t.call(ctx, "getUserProfilePhotos", map[string]any{"user_id": me.ID, "limit": 1}, &photos),
		t.call(ctx, "getMyCommands", struct{}{}, &own),
	); err != nil && ctx.Err() == nil {
		slog.Warn("读取 Telegram 上的资料失败", "error", err)
	}
	avatar := ""
	if len(photos.Photos) > 0 && len(photos.Photos[0]) > 0 {
		if data, err := t.file(ctx, photos.Photos[0][0]); err == nil {
			avatar = picture(data)
		}
	}
	t.change(func(b *Bot) {
		*b = Bot{Username: me.Username, Name: me.FirstName, About: about.Text, Avatar: avatar, ReadsAll: me.ReadsAll, OwnMenu: len(own) > 0}
	})
}

// dress 返回的函数让名字、头像和简介跟着机器人，和 Telegram 上一样时不联系它。
func (t *telegram) dress(h host) func(ctx context.Context) {
	var failed look
	var until time.Time
	return func(ctx context.Context) {
		want, err := h.look(ctx)
		if err != nil {
			return
		}
		t.mu.Lock()
		now, worn := t.bot, t.state.Avatar
		t.mu.Unlock()
		if want.Profile == "" {
			// 自己写过简介或换过头像的，不去改它。
			want.Profile = ProfileOn
			if now.About != "" || now.Avatar != "" {
				want.Profile = ProfileOff
			}
			if err := h.decide(ctx, want.Profile); err != nil {
				return
			}
		}
		want.Hidden = nil
		if want.Profile != ProfileOn {
			t.problem("")
			return
		}
		if time.Now().Before(until) && want.Name == failed.Name && want.About == failed.About && want.Avatar == failed.Avatar {
			return
		}
		if err := t.wear(ctx, h, want, now, worn); err != nil && ctx.Err() == nil {
			failed, until = want, time.Now().Add(dressAgain)
			slog.Warn("更新 Telegram 上的资料失败", "error", err)
			t.problem(err.Error())
			return
		}
		t.problem("")
	}
}

func (t *telegram) problem(text string) {
	t.mu.Lock()
	same := t.bot.Problem == text
	t.mu.Unlock()
	if !same {
		t.change(func(b *Bot) { b.Problem = text })
	}
}

// aboutHelp 接在简介后面，第一次见到它的人才知道能做什么。
const aboutHelp = "发 /help 看能做什么。"

// wear 把不一样的几项换掉。
func (t *telegram) wear(ctx context.Context, h host, want look, now Bot, worn string) error {
	var done bool
	if name := string([]rune(want.Name)[:min(64, len([]rune(want.Name)))]); name != now.Name {
		if err := t.call(ctx, "setMyName", map[string]string{"name": name}, &done); err != nil {
			return err
		}
		t.change(func(b *Bot) { b.Name = name })
	}
	about := clip(strings.Join(strings.Fields(want.About), " "), 100)
	if last, _ := utf8.DecodeLastRuneInString(about); last < utf8.RuneSelf {
		about += " " // 中文标点后面不用空格
	}
	about = strings.TrimSpace(about + aboutHelp)
	if about != now.About {
		// 前者显示在资料页，后者显示在还没有说过话的对话里。
		for method, field := range map[string]string{"setMyShortDescription": "short_description", "setMyDescription": "description"} {
			if err := t.call(ctx, method, map[string]string{field: about}, &done); err != nil {
				return err
			}
		}
		t.change(func(b *Bot) { b.About = about })
	}
	sum := sha256.Sum256([]byte(want.Avatar))
	mark := hex.EncodeToString(sum[:8])
	if want.Avatar == "" || mark == worn {
		return nil
	}
	photo, err := portrait(ctx, want.Avatar)
	if err != nil {
		return fmt.Errorf("头像换不了：%w", err)
	}
	if err := t.post(ctx, "setMyProfilePhoto", "file", "avatar.jpg", photo, map[string]string{"photo": `{"type":"static","photo":"attach://file"}`}, &done); err != nil {
		return err
	}
	t.change(func(b *Bot) { b.Avatar = dataURL("image/jpeg", photo) })
	t.save(h, func(v *tgState) { v.Avatar = mark })
	return nil
}

// portrait 把头像转成 Telegram 接受的 JPEG，透明的地方铺成白色。
func portrait(ctx context.Context, address string) ([]byte, error) {
	var data []byte
	var err error
	if strings.HasPrefix(address, "data:") {
		_, data, err = decode(address)
	} else {
		data, err = download(ctx, address)
	}
	if err != nil {
		return nil, err
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || c.Width*c.Height > 40_000_000 {
		return nil, errors.New("图片格式不支持，或者太大")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Over)
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90})
	return buf.Bytes(), err
}

type tgCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// tgCommandName 是 Telegram 允许的命令名称。
var tgCommandName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// menuLanguages 是另外写一份菜单的语言，其他语言的人看到中文的说明。
var menuLanguages = []string{"", "en", "ja"}

var menuScopes = []struct {
	name             string
	direct, managers bool
}{
	{name: "all_private_chats", direct: true},
	{name: "all_group_chats"},
	{name: "all_chat_administrators", managers: true},
}

// menu 返回的函数把现在能用的命令放进输入框旁的菜单，和上次一样时不联系 Telegram。
// 管理员在 @BotFather 那里自己写过菜单时不去改它。
func (t *telegram) menu(h host) func(ctx context.Context) {
	shown := map[string][]tgCommand{}
	return func(ctx context.Context) {
		t.mu.Lock()
		own := t.bot.OwnMenu
		t.mu.Unlock()
		if own {
			return
		}
		want, err := h.look(ctx)
		if err != nil {
			return
		}
		for _, scope := range menuScopes {
			commands, err := h.commands(ctx, scope.direct, scope.managers)
			if err != nil {
				continue
			}
			for _, language := range menuLanguages {
				list := []tgCommand{}
				for _, c := range commands {
					if !c.Admin && tgCommandName.MatchString(c.Name) && !slices.Contains(want.Hidden, c.Name) && len(list) < 100 {
						list = append(list, tgCommand{c.Name, clip(cmp.Or(c.Locales[language], strings.TrimSpace(c.Description), c.Name), 200)})
					}
				}
				key := scope.name + language
				if old, ok := shown[key]; ok && slices.Equal(list, old) {
					continue
				}
				in := map[string]any{"commands": list, "scope": map[string]string{"type": scope.name}}
				if language != "" {
					in["language_code"] = language
				}
				var done bool
				if err := t.call(ctx, "setMyCommands", in, &done); err == nil {
					shown[key] = list
				} else if ctx.Err() == nil {
					slog.Warn("设置 Telegram 命令菜单失败", "error", err)
				}
			}
		}
	}
}

// settings 修改机器人在 Telegram 上的开关，没有给出的保持不变。
func (t *telegram) settings(ctx context.Context, name string, on bool) error {
	var done bool
	return t.call(ctx, "setMySettings", map[string]bool{name: on}, &done)
}

// readAll 决定群里的话是不是都看得到。
func (t *telegram) readAll(ctx context.Context, on bool) error {
	if err := t.settings(ctx, "can_read_all_group_messages", on); err != nil {
		return err
	}
	t.change(func(b *Bot) { b.ReadsAll = on })
	return nil
}

// takeMenu 去掉管理员自己写的菜单，换成 MofuBot 的。
func (t *telegram) takeMenu(ctx context.Context) error {
	var done bool
	if err := t.call(ctx, "deleteMyCommands", struct{}{}, &done); err != nil {
		return err
	}
	t.change(func(b *Bot) { b.OwnMenu = false })
	t.refresh()
	return nil
}

// manage 让它可以代建别的机器人。
func (t *telegram) manage(ctx context.Context) error {
	t.mu.Lock()
	ready := t.me.Manages
	t.mu.Unlock()
	if ready {
		return nil
	}
	if err := t.settings(ctx, "can_manage_bots", true); err != nil {
		return err
	}
	t.mu.Lock()
	t.me.Manages = true
	t.mu.Unlock()
	return nil
}

// childToken 取得代建的机器人的令牌，renew 为真时换一把，旧的马上失效。
func (t *telegram) childToken(ctx context.Context, id int64, renew bool) (token string, err error) {
	method := "getManagedBotToken"
	if renew {
		method = "replaceManagedBotToken"
	}
	err = t.call(ctx, method, map[string]int64{"user_id": id}, &token)
	return token, err
}
