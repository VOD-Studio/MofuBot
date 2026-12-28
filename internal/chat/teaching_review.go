package chat

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
)

const forgetLessonSource = `DELETE FROM persona_lessons WHERE site_id = ? AND room_id = ? AND message_id = ?`

func isLesson(id string) bool { return strings.HasPrefix(id, lessonPrefix+"_") }

const lessonReviewColumns = `id, room_id,
	(SELECT name FROM chat_rooms WHERE site_id = persona_lessons.site_id AND id = persona_lessons.room_id),
	scope, persona_id, COALESCE((SELECT json_extract(data, '$.name') FROM personas WHERE id = persona_lessons.persona_id), persona_name),
	content, status, updated_at, message_id,
	COALESCE((SELECT sender_name FROM chat_messages m WHERE m.site_id = persona_lessons.site_id
		AND m.room_id = persona_lessons.room_id AND m.id = persona_lessons.message_id), '')`

func scanLessonReview(r interface{ Scan(...any) error }) (v Learned, err error) {
	var updated int64
	err = r.Scan(&v.ID, &v.RoomID, &v.RoomName, &v.Scope, &v.PersonaID, &v.PersonaName, &v.Content, &v.Status, &updated, &v.MessageID, &v.Author)
	v.Kind, v.Source = "lesson", "group_command"
	v.UpdatedAt = time.Unix(updated, 0).UTC()
	return v, err
}

func (s *Service) lessonsForReview(ctx context.Context, siteID string) ([]Learned, error) {
	return store.Query(ctx, s.DB.Read, func(r *sql.Rows) (Learned, error) { return scanLessonReview(r) },
		`SELECT `+lessonReviewColumns+` FROM persona_lessons WHERE site_id = ? ORDER BY status = 'pending' DESC, updated_at DESC, id LIMIT 1000`, siteID)
}

func (s *Service) saveLesson(ctx context.Context, siteID string, v Learned) (*Learned, error) {
	text := lessonText(v.Content)
	if !validLesson(text) {
		return nil, ErrInvalid
	}
	// 修改正文后，即使请求沿用了原有的批准状态，也必须重新审核。
	row := s.DB.Write.QueryRowContext(ctx, `UPDATE persona_lessons SET content = ?1,
		status = CASE WHEN ?2 = 'approved' AND content <> ?1 THEN 'pending' ELSE ?2 END, updated_at = ?3
		WHERE site_id = ?4 AND id = ?5 RETURNING `+lessonReviewColumns, text, v.Status, time.Now().Unix(), siteID, v.ID)
	saved, err := scanLessonReview(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return &saved, err
}
