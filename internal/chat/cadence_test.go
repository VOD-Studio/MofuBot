package chat

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestRoomCadenceWallClock(t *testing.T) {
	for _, tc := range []struct {
		zone, from, to, now string
		quiet               bool
	}{
		{"Asia/Tokyo", "22:00", "07:00", "2026-06-01T12:59:59Z", false},
		{"Asia/Tokyo", "22:00", "07:00", "2026-06-01T13:00:00Z", true},
		{"Asia/Tokyo", "22:00", "07:00", "2026-06-01T15:00:00Z", true},
		{"Asia/Tokyo", "22:00", "07:00", "2026-06-01T21:59:59Z", true},
		{"Asia/Tokyo", "22:00", "07:00", "2026-06-01T22:00:00Z", false},
		{"UTC", "09:00", "10:00", "2026-06-02T09:00:00Z", true},
		{"UTC", "09:00", "10:00", "2026-06-02T10:00:00Z", false},
		// 夏令时回拨，两次 01:30 都落在同一壁钟时段。
		{"America/New_York", "01:15", "01:45", "2026-11-01T05:30:00Z", true},
		{"America/New_York", "01:15", "01:45", "2026-11-01T06:30:00Z", true},
	} {
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		q := &QuietHours{From: tc.from, To: tc.to, Timezone: tc.zone}
		if got := q.active(now); got != tc.quiet {
			t.Errorf("%s 在 %s（%s–%s）免打扰=%v，期望 %v", tc.now, tc.zone, tc.from, tc.to, got, tc.quiet)
		}
	}
}

func TestRoomCadenceSurvivesRestartAndMidnight(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "chat.db")
	open := func() *store.DB {
		t.Helper()
		db, err := store.Open(ctx, dbPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	s := &Service{DB: open()}
	current, _, err := site.NewService(s.DB, nil).Create(ctx, "测试站点")
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 6, 1, 23, 57, 0, 0, time.UTC)
	for _, id := range []string{"a", "b"} {
		if _, _, err := s.save(ctx, current.ID, protocol.ChatRoom{ID: id}, protocol.ChatMessage{ID: "m", SentAt: sent}, "", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveRoom(ctx, current.ID, Room{ID: id, Cadence: &RoomCadence{MinIntervalMinutes: 10}}); err != nil {
			t.Fatal(err)
		}
	}
	s.markProactive(ctx, proactiveTurn{live: s.live(current.ID, "a")}, current.ID, "a", sent)
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	s = &Service{DB: open()}
	for _, tc := range []struct {
		id, want string
		after    time.Duration
	}{
		{"a", "room_cooldown", 10*time.Minute - time.Nanosecond},
		{"b", "", 5 * time.Minute},
		{"a", "", 10 * time.Minute},
	} {
		room, err := s.room(ctx, current.ID, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		turn := proactiveTurn{live: s.live(current.ID, tc.id)}
		got := turn.check(room, sent.Add(tc.after))
		turn.release()
		if got != tc.want {
			t.Errorf("重启后群 %s 在发出 %v 后结果是 %q，期望 %q", tc.id, tc.after, got, tc.want)
		}
	}
}
