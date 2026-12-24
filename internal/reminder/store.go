package reminder

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS reminders (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid      TEXT NOT NULL,
	creator_jid   TEXT NOT NULL,
	mention_jids  TEXT NOT NULL DEFAULT '[]',
	mention_all   INTEGER NOT NULL DEFAULT 0,
	message       TEXT NOT NULL,
	trigger_at    TEXT NOT NULL,
	recurrence    TEXT NOT NULL DEFAULT 'none',
	is_alarm      INTEGER NOT NULL DEFAULT 0,
	nudges_sent   INTEGER NOT NULL DEFAULT 0,
	next_nudge_at TEXT,
	status        TEXT NOT NULL DEFAULT 'pending',
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_reminders_due ON reminders(status, trigger_at);
CREATE INDEX IF NOT EXISTS idx_reminders_chat ON reminders(chat_jid, status);
`

// Store persists reminders and alarms in SQLite.
type Store struct {
	db *sql.DB
}

// NewStore opens (or creates) the SQLite database at dbPath and applies migrations.
func NewStore(dbPath string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	if dbPath == ":memory:" {
		dsn = ":memory:"
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open reminder sqlite db: %w", err)
	}
	// SQLite handles concurrent writers best through a single connection pool slot.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize reminder schema: %w", err)
	}
	// Idempotent migration for existing databases created before mention_all existed.
	_, _ = db.Exec(`ALTER TABLE reminders ADD COLUMN mention_all INTEGER NOT NULL DEFAULT 0`)

	return &Store{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// Create inserts a new reminder and returns it with its assigned ID.
func (s *Store) Create(ctx context.Context, r Reminder) (Reminder, error) {
	if r.Recurrence == "" {
		r.Recurrence = RecurrenceNone
	}
	r.Status = StatusPending
	r.CreatedAt = time.Now().UTC()
	r.TriggerAt = r.TriggerAt.UTC()

	mentionsJSON, err := json.Marshal(nonNilSlice(r.MentionJIDs))
	if err != nil {
		return Reminder{}, fmt.Errorf("marshal mentions: %w", err)
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO reminders (chat_jid, creator_jid, mention_jids, mention_all, message, trigger_at, recurrence, is_alarm, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ChatJID,
		r.CreatorJID,
		string(mentionsJSON),
		boolToInt(r.MentionAll),
		r.Message,
		r.TriggerAt.Format(time.RFC3339),
		string(r.Recurrence),
		boolToInt(r.IsAlarm),
		string(r.Status),
		r.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return Reminder{}, fmt.Errorf("insert reminder: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return Reminder{}, fmt.Errorf("read inserted reminder id: %w", err)
	}
	r.ID = id
	return r, nil
}

// ListActiveByChat returns all pending or actively nudging reminders for a chat.
func (s *Store) ListActiveByChat(ctx context.Context, chatJID string) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, creator_jid, mention_jids, mention_all, message, trigger_at,
		       recurrence, is_alarm, nudges_sent, next_nudge_at, status, created_at
		FROM reminders
		WHERE chat_jid = ? AND status IN ('pending', 'nudging')
		ORDER BY trigger_at ASC`,
		chatJID,
	)
	if err != nil {
		return nil, fmt.Errorf("list active reminders: %w", err)
	}
	defer rows.Close()

	return scanReminders(rows)
}

// DueReminders returns reminders whose trigger_at or next_nudge_at has passed.
func (s *Store) DueReminders(ctx context.Context, now time.Time) ([]Reminder, error) {
	nowStr := now.UTC().Format(time.RFC3339)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, creator_jid, mention_jids, mention_all, message, trigger_at,
		       recurrence, is_alarm, nudges_sent, next_nudge_at, status, created_at
		FROM reminders
		WHERE (status = 'pending' AND trigger_at <= ?)
		   OR (status = 'nudging' AND next_nudge_at <= ?)
		ORDER BY trigger_at ASC`,
		nowStr, nowStr,
	)
	if err != nil {
		return nil, fmt.Errorf("query due reminders: %w", err)
	}
	defer rows.Close()

	return scanReminders(rows)
}

// Cancel marks a specific reminder in a chat as cancelled.
func (s *Store) Cancel(ctx context.Context, chatJID string, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE reminders
		SET status = 'cancelled', next_nudge_at = NULL
		WHERE id = ? AND chat_jid = ? AND status IN ('pending', 'nudging')`,
		id, chatJID,
	)
	if err != nil {
		return false, fmt.Errorf("cancel reminder %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

// StopActiveAlarms stops all currently ringing/nudging alarms in a chat.
func (s *Store) StopActiveAlarms(ctx context.Context, chatJID string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE reminders
		SET status = 'completed', next_nudge_at = NULL
		WHERE chat_jid = ? AND status = 'nudging'`,
		chatJID,
	)
	if err != nil {
		return 0, fmt.Errorf("stop active alarms: %w", err)
	}
	return res.RowsAffected()
}

// MarkNudging updates an alarm after sending a nudge and schedules the next one.
func (s *Store) MarkNudging(ctx context.Context, id int64, nudgesSent int, nextNudgeAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE reminders
		SET status = 'nudging', nudges_sent = ?, next_nudge_at = ?
		WHERE id = ?`,
		nudgesSent, nextNudgeAt.UTC().Format(time.RFC3339), id,
	)
	return err
}

// Reschedule advances a recurring reminder to its next trigger time.
func (s *Store) Reschedule(ctx context.Context, id int64, nextTriggerAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE reminders
		SET status = 'pending', trigger_at = ?, nudges_sent = 0, next_nudge_at = NULL
		WHERE id = ?`,
		nextTriggerAt.UTC().Format(time.RFC3339), id,
	)
	return err
}

// MarkCompleted marks a one-shot reminder or finished alarm as completed.
func (s *Store) MarkCompleted(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE reminders
		SET status = 'completed', next_nudge_at = NULL
		WHERE id = ?`,
		id,
	)
	return err
}

func scanReminders(rows *sql.Rows) ([]Reminder, error) {
	var reminders []Reminder
	for rows.Next() {
		var (
			r             Reminder
			mentionsRaw   string
			mentionAllInt int
			triggerRaw    string
			recurrence    string
			isAlarmInt    int
			nextNudge     sql.NullString
			status        string
			createdRaw    string
		)
		if err := rows.Scan(
			&r.ID, &r.ChatJID, &r.CreatorJID, &mentionsRaw, &mentionAllInt, &r.Message,
			&triggerRaw, &recurrence, &isAlarmInt, &r.NudgesSent,
			&nextNudge, &status, &createdRaw,
		); err != nil {
			return nil, fmt.Errorf("scan reminder row: %w", err)
		}

		_ = json.Unmarshal([]byte(mentionsRaw), &r.MentionJIDs)
		r.MentionAll = mentionAllInt == 1
		r.TriggerAt, _ = time.Parse(time.RFC3339, triggerRaw)
		r.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		r.Recurrence = Recurrence(recurrence)
		r.IsAlarm = isAlarmInt == 1
		r.Status = Status(status)
		if nextNudge.Valid && nextNudge.String != "" {
			if parsed, err := time.Parse(time.RFC3339, nextNudge.String); err == nil {
				r.NextNudgeAt = &parsed
			}
		}

		reminders = append(reminders, r)
	}
	return reminders, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilSlice(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
