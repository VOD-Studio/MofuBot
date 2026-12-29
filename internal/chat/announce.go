package chat

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

var (
	// ErrAway 表示现在不能在这个聊天室说话，可以稍后再试。
	ErrAway = errors.New("现在不能在这个聊天室说话")
	// ErrBlocked 表示文字含有屏蔽词，再试也不会发出。
	ErrBlocked = errors.New("文字含有屏蔽词")
)

// Announcement 是一个打开了“更新后告诉大家”的群，以及已经说到哪里。
type Announcement struct {
	SiteID, RoomID string
	// Version 是说过的 MofuBot 版本，为空表示刚打开，还没有起点。
	Version string
}

// Announcements 列出要在更新后发出更新日志的群。
func (s *Service) Announcements(ctx context.Context) ([]Announcement, error) {
	return store.Query(ctx, s.DB.Read, func(r *sql.Rows) (v Announcement, err error) {
		err = r.Scan(&v.SiteID, &v.RoomID, &v.Version)
		return v, err
	}, `SELECT site_id, id, announced_version FROM chat_rooms WHERE announce = 1 ORDER BY site_id, id`)
}

// Announced 记下说到了哪里。期间关掉开关的不记，再次打开时重新开始。
func (s *Service) Announced(ctx context.Context, v Announcement) error {
	_, err := s.DB.Write.ExecContext(ctx, `UPDATE chat_rooms SET announced_version = ? WHERE site_id = ? AND id = ? AND announce = 1`, v.Version, v.SiteID, v.RoomID)
	return err
}

// Post 把写好的文字原样发到聊天室。安静中、没有连接或关闭了聊天时返回 ErrAway，含有屏蔽词时返回 ErrBlocked。
func (s *Service) Post(ctx context.Context, current *site.Site, roomID, text string) error {
	return s.Tell(ctx, current, roomID, "", text, nil)
}

// Tell 和 Post 一样，另外可以引用一条消息，带上一段声音，这时 text 是声音的内容。
func (s *Service) Tell(ctx context.Context, current *site.Site, roomID, replyTo, text string, voice *llm.Sound) error {
	config, _, err := s.profile(ctx, current.ID, roomID)
	if err != nil {
		return err
	}
	room, err := s.room(ctx, current.ID, roomID)
	if err != nil {
		return err
	}
	if settings.Blocked(text, config.Chat.BlockedWords) {
		return ErrBlocked
	}
	if !config.Chat.Enabled || time.Now().Before(room.PausedUntil) || !s.reach(current, roomID).Online {
		return ErrAway
	}
	out := protocol.ChatOutgoing{RoomID: roomID, ReplyTo: replyTo, Text: clip(strings.TrimSpace(text), maxText)}
	if voice != nil {
		out.Voice = dataURL(voice.MIME, voice.Data)
	}
	if !s.send(current.ID, out) {
		return ErrAway
	}
	return nil
}

// DeliverProactive 执行受控主动通知投递，严格校验聊天开关、暂停、安静时段、在线与屏蔽词；
// mode 为 in_character 时会结合当前人设与心情自然转述，失败时安全回退原文。
func (s *Service) DeliverProactive(ctx context.Context, current *site.Site, roomID, mode, text string, now time.Time) (string, error) {
	started := time.Now()
	config, p, err := s.profile(ctx, current.ID, roomID)
	if err != nil {
		return "", err
	}
	room, err := s.room(ctx, current.ID, roomID)
	if err != nil {
		return "", err
	}
	if !config.Chat.Enabled {
		return "room_disabled", nil
	}
	if now.Before(room.PausedUntil) {
		return "room_paused", nil
	}
	if config.Chat.FrequencyAt(1.0, now.In(config.Location())) <= 0 {
		return "quiet_hours", nil
	}
	if !s.reach(current, roomID).Online {
		return "offline", nil
	}
	if settings.Blocked(text, config.Chat.BlockedWords) {
		return "blocked", nil
	}
	group := !room.Direct && !room.Comments
	var turn proactiveTurn
	if group {
		turn.live = s.live(current.ID, roomID)
		defer turn.release()
		if reason := turn.check(room, now); reason != "" {
			return reason, nil
		}
	}
	finalText := strings.TrimSpace(text)
	if mode == "in_character" && s.Assistant.Models.Ready(ctx, models.TaskChat) {
		moodKey := s.moodKey(ctx, current.ID, *room, p)
		spoken, err := s.Assistant.Speak(ctx, assistant.Speech{
			Site: current, RoomID: roomID, Persona: &p, Mood: moodKey,
			Direct: room.Direct, Scene: "proactive",
			Rules:     "你正在主动向大家发一条简短自然的通知或问候。请用你平时说话的口吻把给定内容自然说出来，不要编造未给出的事实，不超过两句话。",
			Situation: "主动通知要点：" + finalText,
			Text:      finalText,
		})
		if err == nil && strings.TrimSpace(spoken.Text) != "" && !settings.Blocked(spoken.Text, config.Chat.BlockedWords) {
			finalText = strings.TrimSpace(spoken.Text)
		}
	}
	if group {
		currentRoom, err := s.room(ctx, current.ID, roomID)
		if err != nil {
			return "", err
		}
		at := now.Add(time.Since(started))
		if at.Before(currentRoom.PausedUntil) {
			return "room_paused", nil
		}
		if config.Chat.FrequencyAt(1, at.In(config.Location())) <= 0 {
			return "quiet_hours", nil
		}
		if reason := turn.check(currentRoom, at); reason != "" {
			return reason, nil
		}
	}
	if !s.send(current.ID, protocol.ChatOutgoing{RoomID: roomID, Text: clip(finalText, maxText)}) {
		return "offline", nil
	}
	if group {
		s.markProactive(ctx, turn, current.ID, roomID, now.Add(time.Since(started)))
	}
	return "", nil
}
