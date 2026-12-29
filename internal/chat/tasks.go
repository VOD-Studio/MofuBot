package chat

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	taskEventDedupTTL      = 15 * time.Minute
	taskCooldownWindow     = 10 * time.Minute
	taskMaxRunsPerWindow   = 3
	taskExecuteTimeout     = 45 * time.Second
	taskTriggerAllRoomMask = "*"
)

func normalizeTaskTriggers(raw []string) ([]string, error) {
	var out []string
	for _, item := range raw {
		t := strings.TrimSpace(item)
		if t != protocol.ChatTaskTriggerOnMuted && t != protocol.ChatTaskTriggerOnKicked {
			return nil, fmt.Errorf("%w: 不支持的触发条件 %q", ErrInvalid, t)
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: 至少需要一个触发条件", ErrInvalid)
	}
	return out, nil
}

func scanChatTask(scan func(dest ...any) error) (protocol.ChatTask, error) {
	var (
		t            protocol.ChatTask
		triggersJSON string
		enabled      int
		createdUnix  int64
		updatedUnix  int64
	)
	if err := scan(
		&t.ID, &t.CreatorUserID, &t.DMRoomID, &t.RoomID, &t.RoomName, &t.Peer,
		&t.TargetUserID, &t.TargetName, &triggersJSON, &enabled, &createdUnix, &updatedUnix,
	); err != nil {
		return protocol.ChatTask{}, err
	}
	_ = json.Unmarshal([]byte(triggersJSON), &t.Triggers)
	if t.Triggers == nil {
		t.Triggers = []string{}
	}
	t.Enabled = enabled != 0
	t.CreatedAt = time.Unix(createdUnix, 0).UTC()
	t.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	return t, nil
}

// ListTasks 返回某站点下指定用户创建的自动守护任务列表。
func (s *Service) ListTasks(ctx context.Context, siteID, creatorUserID string) ([]protocol.ChatTask, error) {
	creatorUserID = strings.TrimSpace(creatorUserID)
	if creatorUserID == "" {
		return nil, fmt.Errorf("%w: user_id 不能为空", ErrInvalid)
	}
	rows, err := s.DB.Read.QueryContext(ctx, `
		SELECT id, creator_user_id, dm_room_id, room_id, room_name, peer,
		       target_user_id, target_name, triggers_json, enabled, created_at, updated_at
		FROM chat_tasks
		WHERE site_id = ? AND creator_user_id = ?
		ORDER BY created_at DESC, id DESC`,
		siteID, creatorUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []protocol.ChatTask{}
	for rows.Next() {
		t, err := scanChatTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTask 新增或更新一条自动守护任务；同一创建人、群范围和保护对象会合并更新触发项并重新启用。
func (s *Service) CreateTask(ctx context.Context, siteID string, in protocol.ChatTaskCreate) (protocol.ChatTask, error) {
	in.CreatorUserID = strings.TrimSpace(in.CreatorUserID)
	in.DMRoomID = strings.TrimSpace(in.DMRoomID)
	in.RoomID = strings.TrimSpace(in.RoomID)
	in.RoomName = strings.TrimSpace(in.RoomName)
	in.Peer = strings.TrimSpace(in.Peer)
	in.TargetUserID = strings.TrimSpace(in.TargetUserID)
	in.TargetName = strings.TrimSpace(in.TargetName)
	if in.CreatorUserID == "" || in.DMRoomID == "" || in.RoomID == "" || in.TargetUserID == "" {
		return protocol.ChatTask{}, fmt.Errorf("%w: creator_user_id、dm_room_id、room_id 和 target_user_id 必填", ErrInvalid)
	}
	if strings.HasPrefix(in.DMRoomID, ExternalPrefix) || (in.RoomID != taskTriggerAllRoomMask && strings.HasPrefix(in.RoomID, ExternalPrefix)) {
		return protocol.ChatTask{}, fmt.Errorf("%w: 聊天室编号不能以 %s 开头", ErrInvalid, ExternalPrefix)
	}
	triggers, err := normalizeTaskTriggers(in.Triggers)
	if err != nil {
		return protocol.ChatTask{}, err
	}
	triggersBytes, _ := json.Marshal(triggers)
	now := time.Now().UTC().Truncate(time.Second)

	var existingID string
	var createdUnix int64
	err = s.DB.Write.QueryRowContext(ctx, `
		SELECT id, created_at FROM chat_tasks
		WHERE site_id = ? AND creator_user_id = ? AND room_id = ? AND target_user_id = ?
		LIMIT 1`,
		siteID, in.CreatorUserID, in.RoomID, in.TargetUserID,
	).Scan(&existingID, &createdUnix)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return protocol.ChatTask{}, err
	}

	if existingID != "" {
		if _, err := s.DB.Write.ExecContext(ctx, `
			UPDATE chat_tasks
			SET dm_room_id = ?, room_name = ?, peer = ?, target_name = ?,
			    triggers_json = ?, enabled = 1, updated_at = ?
			WHERE id = ? AND site_id = ?`,
			in.DMRoomID, in.RoomName, in.Peer, in.TargetName,
			string(triggersBytes), now.Unix(), existingID, siteID,
		); err != nil {
			return protocol.ChatTask{}, err
		}
		return protocol.ChatTask{
			ID: existingID, CreatorUserID: in.CreatorUserID, DMRoomID: in.DMRoomID,
			RoomID: in.RoomID, RoomName: in.RoomName, Peer: in.Peer,
			TargetUserID: in.TargetUserID, TargetName: in.TargetName,
			Triggers: triggers, Enabled: true,
			CreatedAt: time.Unix(createdUnix, 0).UTC(), UpdatedAt: now,
		}, nil
	}

	var count int
	if err := s.DB.Write.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_tasks WHERE site_id = ? AND creator_user_id = ?`, siteID, in.CreatorUserID).Scan(&count); err != nil {
		return protocol.ChatTask{}, err
	}
	if count >= protocol.MaxChatTasksPerUser {
		return protocol.ChatTask{}, fmt.Errorf("%w: 每位用户最多保留 %d 条守护任务", ErrInvalid, protocol.MaxChatTasksPerUser)
	}

	id := store.NewID("task")
	if _, err := s.DB.Write.ExecContext(ctx, `
		INSERT INTO chat_tasks
		  (id, site_id, creator_user_id, dm_room_id, room_id, room_name, peer,
		   target_user_id, target_name, triggers_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, siteID, in.CreatorUserID, in.DMRoomID, in.RoomID, in.RoomName, in.Peer,
		in.TargetUserID, in.TargetName, string(triggersBytes), now.Unix(), now.Unix(),
	); err != nil {
		return protocol.ChatTask{}, err
	}
	return protocol.ChatTask{
		ID: id, CreatorUserID: in.CreatorUserID, DMRoomID: in.DMRoomID,
		RoomID: in.RoomID, RoomName: in.RoomName, Peer: in.Peer,
		TargetUserID: in.TargetUserID, TargetName: in.TargetName,
		Triggers: triggers, Enabled: true,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

// ToggleTask 切换任务启用状态，只允许创建人本人操作。
func (s *Service) ToggleTask(ctx context.Context, siteID, creatorUserID, taskID string) (protocol.ChatTask, error) {
	creatorUserID = strings.TrimSpace(creatorUserID)
	taskID = strings.TrimSpace(taskID)
	if creatorUserID == "" || taskID == "" {
		return protocol.ChatTask{}, fmt.Errorf("%w: user_id 和 task_id 必填", ErrInvalid)
	}
	row := s.DB.Write.QueryRowContext(ctx, `
		SELECT id, creator_user_id, dm_room_id, room_id, room_name, peer,
		       target_user_id, target_name, triggers_json, enabled, created_at, updated_at
		FROM chat_tasks
		WHERE id = ? AND site_id = ? AND creator_user_id = ?`,
		taskID, siteID, creatorUserID,
	)
	task, err := scanChatTask(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return protocol.ChatTask{}, store.ErrNotFound
	}
	if err != nil {
		return protocol.ChatTask{}, err
	}
	nextEnabled := 1
	if task.Enabled {
		nextEnabled = 0
	}
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := s.DB.Write.ExecContext(ctx, `
		UPDATE chat_tasks SET enabled = ?, updated_at = ?
		WHERE id = ? AND site_id = ? AND creator_user_id = ?`,
		nextEnabled, now.Unix(), taskID, siteID, creatorUserID,
	); err != nil {
		return protocol.ChatTask{}, err
	}
	task.Enabled = nextEnabled != 0
	task.UpdatedAt = now
	return task, nil
}

// DeleteTask 删除一条自动守护任务，只允许创建人本人操作。
func (s *Service) DeleteTask(ctx context.Context, siteID, creatorUserID, taskID string) error {
	creatorUserID = strings.TrimSpace(creatorUserID)
	taskID = strings.TrimSpace(taskID)
	if creatorUserID == "" || taskID == "" {
		return fmt.Errorf("%w: user_id 和 task_id 必填", ErrInvalid)
	}
	res, err := s.DB.Write.ExecContext(ctx, `
		DELETE FROM chat_tasks
		WHERE id = ? AND site_id = ? AND creator_user_id = ?`,
		taskID, siteID, creatorUserID,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

// HandleMemberEvent 接收网站上报的成员禁言或踢出事件，匹配已启用的守护任务后派发执行并回发私聊通知。
func (s *Service) HandleMemberEvent(ctx context.Context, current *site.Site, ev protocol.ChatEvent) error {
	ev.EventID = strings.TrimSpace(ev.EventID)
	ev.Type = strings.TrimSpace(ev.Type)
	ev.RoomID = strings.TrimSpace(ev.RoomID)
	ev.RoomName = strings.TrimSpace(ev.RoomName)
	ev.TargetUserID = strings.TrimSpace(ev.TargetUserID)
	ev.TargetName = strings.TrimSpace(ev.TargetName)
	if ev.EventID == "" || ev.RoomID == "" || ev.TargetUserID == "" {
		return fmt.Errorf("%w: event_id、room_id 和 target_user_id 必填", ErrInvalid)
	}
	if strings.HasPrefix(ev.RoomID, ExternalPrefix) {
		return fmt.Errorf("%w: 聊天室编号不能以 %s 开头", ErrInvalid, ExternalPrefix)
	}

	var trigger, action, eventVerb, actionVerb string
	switch ev.Type {
	case protocol.ChatEventMemberMuted:
		if !ev.Muted {
			return nil
		}
		trigger = protocol.ChatTaskTriggerOnMuted
		action = protocol.ChatTaskActionUnmute
		eventVerb = "被禁言"
		actionVerb = "解除禁言"
	case protocol.ChatEventMemberKicked:
		trigger = protocol.ChatTaskTriggerOnKicked
		action = protocol.ChatTaskActionInvite
		eventVerb = "被移出群聊"
		actionVerb = "重新邀请进群"
	default:
		return fmt.Errorf("%w: 不支持的事件类型 %q", ErrInvalid, ev.Type)
	}

	if !s.claimTaskEvent(current.ID, ev.EventID, time.Now()) {
		return nil
	}

	rows, err := s.DB.Read.QueryContext(ctx, `
		SELECT id, creator_user_id, dm_room_id, room_id, room_name, peer,
		       target_user_id, target_name, triggers_json, enabled, created_at, updated_at
		FROM chat_tasks
		WHERE site_id = ? AND target_user_id = ? AND enabled = 1
		  AND (room_id = ? OR room_id = '*')
		ORDER BY CASE WHEN room_id = ? THEN 0 ELSE 1 END, updated_at DESC`,
		current.ID, ev.TargetUserID, ev.RoomID, ev.RoomID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var matched []protocol.ChatTask
	seenCreators := map[string]bool{}
	for rows.Next() {
		task, err := scanChatTask(rows.Scan)
		if err != nil {
			return err
		}
		if !slices.Contains(task.Triggers, trigger) {
			continue
		}
		// 同一创建人对同一对象同时配了单群任务和全局任务时，只执行优先匹配到的那一条。
		if seenCreators[task.CreatorUserID] {
			continue
		}
		seenCreators[task.CreatorUserID] = true
		matched = append(matched, task)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(matched) == 0 || s.Broker == nil {
		return nil
	}

	roomLabel := cmp.Or(ev.RoomName, matched[0].RoomName, ev.RoomID)
	if !s.allowTaskRun(current.ID, ev.RoomID, ev.TargetUserID, action, time.Now()) {
		for _, task := range matched {
			who := taskTargetLabel(task, ev)
			s.send(current.ID, protocol.ChatOutgoing{
				RoomID: task.DMRoomID,
				Text:   fmt.Sprintf("检测到%s在「%s」%s，但 10 分钟内自动恢复已达上限（%d 次），为避免死循环已暂停本次自动%s。", who, roomLabel, eventVerb, taskMaxRunsPerWindow, actionVerb),
			})
		}
		return nil
	}

	for _, task := range matched {
		task := task
		s.wg.Go(func() {
			s.dispatchGuardTask(current.ID, task, ev, roomLabel, action, eventVerb, actionVerb)
		})
	}
	return nil
}

func taskTargetLabel(task protocol.ChatTask, ev protocol.ChatEvent) string {
	if task.CreatorUserID == ev.TargetUserID {
		return "你"
	}
	if name := cmp.Or(ev.TargetName, task.TargetName); name != "" {
		return "「" + name + "」"
	}
	return "目标成员"
}

func (s *Service) dispatchGuardTask(siteID string, task protocol.ChatTask, ev protocol.ChatEvent, roomLabel, action, eventVerb, actionVerb string) {
	runCtx, cancel := context.WithTimeout(context.Background(), taskExecuteTimeout)
	defer cancel()

	args, _ := json.Marshal(protocol.TaskExecuteArgs{
		TaskID:         task.ID,
		RoomID:         ev.RoomID,
		RoomName:       roomLabel,
		Action:         action,
		TargetUserID:   ev.TargetUserID,
		TargetName:     cmp.Or(ev.TargetName, task.TargetName),
		CreatorUserID:  task.CreatorUserID,
		TriggerEventID: ev.EventID,
	})
	res, err := s.Broker.Do(runCtx, broker.Request{
		SiteID: siteID,
		Function: protocol.Function{
			Name:  protocol.TaskExecuteFunction,
			Title: "自动守护：" + actionVerb,
			Risk:  protocol.RiskWrite,
			Own:   true,
		},
		Arguments: args,
	})
	who := taskTargetLabel(task, ev)
	if err != nil {
		slog.Warn("自动守护任务派发失败", "site", siteID, "task", task.ID, "action", action, "error", err)
		s.send(siteID, protocol.ChatOutgoing{
			RoomID: task.DMRoomID,
			Text:   fmt.Sprintf("检测到%s在「%s」%s，尝试按守护任务%s时站点暂时无响应。", who, roomLabel, eventVerb, actionVerb),
		})
		return
	}
	if res == nil {
		return
	}
	switch res.Status {
	case protocol.ResultOK:
		var payload struct {
			Reply string `json:"reply"`
		}
		if len(res.Content) > 0 && json.Unmarshal(res.Content, &payload) == nil && strings.TrimSpace(payload.Reply) != "" {
			s.send(siteID, protocol.ChatOutgoing{RoomID: task.DMRoomID, Text: strings.TrimSpace(payload.Reply)})
			return
		}
		s.send(siteID, protocol.ChatOutgoing{
			RoomID: task.DMRoomID,
			Text:   fmt.Sprintf("检测到%s在「%s」%s，已按守护任务为你%s。", who, roomLabel, eventVerb, actionVerb),
		})
	case protocol.ResultError:
		reason := "站点拒绝执行"
		if res.Error != nil && strings.TrimSpace(res.Error.Message) != "" {
			reason = strings.TrimSpace(res.Error.Message)
		}
		s.send(siteID, protocol.ChatOutgoing{
			RoomID: task.DMRoomID,
			Text:   fmt.Sprintf("检测到%s在「%s」%s，按守护任务%s未成功：%s", who, roomLabel, eventVerb, actionVerb, reason),
		})
	}
}

func (s *Service) claimTaskEvent(siteID, eventID string, now time.Time) bool {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	if s.seenEvents == nil {
		s.seenEvents = map[string]time.Time{}
	}
	cutoff := now.Add(-taskEventDedupTTL)
	for k, ts := range s.seenEvents {
		if ts.Before(cutoff) {
			delete(s.seenEvents, k)
		}
	}
	key := siteID + "\x00" + eventID
	if _, exists := s.seenEvents[key]; exists {
		return false
	}
	s.seenEvents[key] = now
	return true
}

func (s *Service) allowTaskRun(siteID, roomID, targetUserID, action string, now time.Time) bool {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	if s.taskRuns == nil {
		s.taskRuns = map[string][]time.Time{}
	}
	cutoff := now.Add(-taskCooldownWindow)
	key := siteID + "\x00" + roomID + "\x00" + targetUserID + "\x00" + action
	kept := s.taskRuns[key][:0]
	for _, ts := range s.taskRuns[key] {
		if !ts.Before(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= taskMaxRunsPerWindow {
		s.taskRuns[key] = kept
		return false
	}
	s.taskRuns[key] = append(kept, now)
	return true
}
