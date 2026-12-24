package group

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const maxMessagesPerChat = 250

const schemaSQL = `
CREATE TABLE IF NOT EXISTS chat_messages (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid    TEXT NOT NULL,
	sender_name TEXT NOT NULL,
	text        TEXT NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_chat_messages_chat ON chat_messages(chat_jid, id DESC);

CREATE TABLE IF NOT EXISTS group_lists (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid   TEXT NOT NULL,
	list_name  TEXT NOT NULL,
	item       TEXT NOT NULL,
	added_by   TEXT NOT NULL,
	done       INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_group_lists_chat ON group_lists(chat_jid, list_name, done);

CREATE TABLE IF NOT EXISTS expenses (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid     TEXT NOT NULL,
	payer        TEXT NOT NULL,
	amount_cents INTEGER NOT NULL,
	currency     TEXT NOT NULL DEFAULT 'USD',
	description  TEXT NOT NULL,
	participants TEXT NOT NULL,
	settled      INTEGER NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_expenses_chat ON expenses(chat_jid, settled);

CREATE TABLE IF NOT EXISTS birthdays (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid         TEXT NOT NULL,
	person_name      TEXT NOT NULL,
	month            INTEGER NOT NULL,
	day              INTEGER NOT NULL,
	last_wished_year INTEGER NOT NULL DEFAULT 0,
	UNIQUE(chat_jid, person_name)
);
CREATE INDEX IF NOT EXISTS idx_birthdays_date ON birthdays(month, day);
`

// ChatMessage is a buffered group message used for catch-up summaries.
type ChatMessage struct {
	ID         int64
	ChatJID    string
	SenderName string
	Text       string
	CreatedAt  time.Time
}

// ListItem is a single entry in a named group list (todo, shopping, movies, etc.).
type ListItem struct {
	ID        int64
	ChatJID   string
	ListName  string
	Item      string
	AddedBy   string
	Done      bool
	CreatedAt time.Time
}

// Expense records a shared group cost split evenly across Participants.
type Expense struct {
	ID           int64
	ChatJID      string
	Payer        string
	AmountCents  int64
	Currency     string
	Description  string
	Participants []string
	Settled      bool
	CreatedAt    time.Time
}

// Birthday tracks a group member's annual birthday for morning shoutouts.
type Birthday struct {
	ID             int64
	ChatJID        string
	PersonName     string
	Month          int
	Day            int
	LastWishedYear int
}

// Store persists group productivity data in SQLite.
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
		return nil, fmt.Errorf("open group sqlite db: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize group schema: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// --- Chat History Buffer (for /summary) ---

// SaveMessage appends a message to the chat buffer and trims old entries beyond maxMessagesPerChat.
func (s *Store) SaveMessage(ctx context.Context, chatJID, senderName, text string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO chat_messages (chat_jid, sender_name, text, created_at)
		VALUES (?, ?, ?, ?)`,
		chatJID, senderName, text, now,
	); err != nil {
		return fmt.Errorf("insert chat message: %w", err)
	}

	// Keep only the most recent maxMessagesPerChat messages per chat.
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM chat_messages
		WHERE chat_jid = ? AND id NOT IN (
			SELECT id FROM chat_messages WHERE chat_jid = ? ORDER BY id DESC LIMIT ?
		)`,
		chatJID, chatJID, maxMessagesPerChat,
	)
	return err
}

// RecentMessages returns up to limit recent messages in chronological order.
func (s *Store) RecentMessages(ctx context.Context, chatJID string, limit int) ([]ChatMessage, error) {
	if limit <= 0 || limit > maxMessagesPerChat {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, sender_name, text, created_at
		FROM (
			SELECT id, chat_jid, sender_name, text, created_at
			FROM chat_messages
			WHERE chat_jid = ?
			ORDER BY id DESC
			LIMIT ?
		)
		ORDER BY id ASC`,
		chatJID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query recent messages: %w", err)
	}
	defer rows.Close()

	var messages []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var createdRaw string
		if err := rows.Scan(&m.ID, &m.ChatJID, &m.SenderName, &m.Text, &createdRaw); err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		m.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

// --- Shared Group Lists ---

// AddListItem inserts an item into a named list (defaults to "todo").
func (s *Store) AddListItem(ctx context.Context, chatJID, listName, item, addedBy string) (ListItem, error) {
	name := normalizeListName(listName)
	now := time.Now().UTC()

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO group_lists (chat_jid, list_name, item, added_by, done, created_at)
		VALUES (?, ?, ?, ?, 0, ?)`,
		chatJID, name, strings.TrimSpace(item), addedBy, now.Format(time.RFC3339),
	)
	if err != nil {
		return ListItem{}, fmt.Errorf("insert list item: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ListItem{}, err
	}
	return ListItem{
		ID:        id,
		ChatJID:   chatJID,
		ListName:  name,
		Item:      strings.TrimSpace(item),
		AddedBy:   addedBy,
		CreatedAt: now,
	}, nil
}

// GetListItems returns open items for a chat, optionally filtered by listName.
func (s *Store) GetListItems(ctx context.Context, chatJID, listName string) ([]ListItem, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(listName) != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, chat_jid, list_name, item, added_by, done, created_at
			FROM group_lists
			WHERE chat_jid = ? AND list_name = ? AND done = 0
			ORDER BY id ASC`,
			chatJID, normalizeListName(listName),
		)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, chat_jid, list_name, item, added_by, done, created_at
			FROM group_lists
			WHERE chat_jid = ? AND done = 0
			ORDER BY list_name ASC, id ASC`,
			chatJID,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("query list items: %w", err)
	}
	defer rows.Close()

	var items []ListItem
	for rows.Next() {
		var li ListItem
		var doneInt int
		var createdRaw string
		if err := rows.Scan(&li.ID, &li.ChatJID, &li.ListName, &li.Item, &li.AddedBy, &doneInt, &createdRaw); err != nil {
			return nil, err
		}
		li.Done = doneInt == 1
		li.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		items = append(items, li)
	}
	return items, rows.Err()
}

// CompleteListItem marks a list item as done.
func (s *Store) CompleteListItem(ctx context.Context, chatJID string, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE group_lists SET done = 1 WHERE id = ? AND chat_jid = ? AND done = 0`,
		id, chatJID,
	)
	if err != nil {
		return false, fmt.Errorf("complete list item %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

// --- Expense Splitter ---

// AddExpense records an unsettled shared expense.
func (s *Store) AddExpense(ctx context.Context, exp Expense) (Expense, error) {
	if strings.TrimSpace(exp.Currency) == "" {
		exp.Currency = "USD"
	}
	exp.Currency = strings.ToUpper(strings.TrimSpace(exp.Currency))
	exp.CreatedAt = time.Now().UTC()

	participantsJSON, err := json.Marshal(exp.Participants)
	if err != nil {
		return Expense{}, fmt.Errorf("marshal participants: %w", err)
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO expenses (chat_jid, payer, amount_cents, currency, description, participants, settled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?)`,
		exp.ChatJID,
		strings.TrimSpace(exp.Payer),
		exp.AmountCents,
		exp.Currency,
		strings.TrimSpace(exp.Description),
		string(participantsJSON),
		exp.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return Expense{}, fmt.Errorf("insert expense: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Expense{}, err
	}
	exp.ID = id
	return exp, nil
}

// UnsettledExpenses returns all open expenses for a chat.
func (s *Store) UnsettledExpenses(ctx context.Context, chatJID string) ([]Expense, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, payer, amount_cents, currency, description, participants, settled, created_at
		FROM expenses
		WHERE chat_jid = ? AND settled = 0
		ORDER BY id ASC`,
		chatJID,
	)
	if err != nil {
		return nil, fmt.Errorf("query unsettled expenses: %w", err)
	}
	defer rows.Close()

	var list []Expense
	for rows.Next() {
		var e Expense
		var participantsRaw string
		var settledInt int
		var createdRaw string
		if err := rows.Scan(
			&e.ID, &e.ChatJID, &e.Payer, &e.AmountCents, &e.Currency,
			&e.Description, &participantsRaw, &settledInt, &createdRaw,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(participantsRaw), &e.Participants)
		e.Settled = settledInt == 1
		e.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		list = append(list, e)
	}
	return list, rows.Err()
}

// SettleExpenses marks all open expenses in a chat as settled.
func (s *Store) SettleExpenses(ctx context.Context, chatJID string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE expenses SET settled = 1 WHERE chat_jid = ? AND settled = 0`,
		chatJID,
	)
	if err != nil {
		return 0, fmt.Errorf("settle expenses: %w", err)
	}
	return res.RowsAffected()
}

// --- Birthdays ---

// UpsertBirthday adds or updates a person's birthday in a chat.
func (s *Store) UpsertBirthday(ctx context.Context, chatJID, personName string, month, day int) (Birthday, error) {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return Birthday{}, fmt.Errorf("invalid birthday date %02d-%02d", month, day)
	}
	cleanName := strings.TrimSpace(personName)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO birthdays (chat_jid, person_name, month, day, last_wished_year)
		VALUES (?, ?, ?, ?, 0)
		ON CONFLICT(chat_jid, person_name) DO UPDATE SET month = excluded.month, day = excluded.day`,
		chatJID, cleanName, month, day,
	)
	if err != nil {
		return Birthday{}, fmt.Errorf("upsert birthday: %w", err)
	}
	return Birthday{
		ChatJID:    chatJID,
		PersonName: cleanName,
		Month:      month,
		Day:        day,
	}, nil
}

// ListBirthdays returns all birthdays saved for a chat, ordered by calendar date.
func (s *Store) ListBirthdays(ctx context.Context, chatJID string) ([]Birthday, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, person_name, month, day, last_wished_year
		FROM birthdays
		WHERE chat_jid = ?
		ORDER BY month ASC, day ASC, person_name ASC`,
		chatJID,
	)
	if err != nil {
		return nil, fmt.Errorf("list birthdays: %w", err)
	}
	defer rows.Close()

	return scanBirthdays(rows)
}

// RemoveBirthday deletes a saved birthday by name in a chat (case-insensitive).
func (s *Store) RemoveBirthday(ctx context.Context, chatJID, personName string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM birthdays WHERE chat_jid = ? AND LOWER(person_name) = LOWER(?)`,
		chatJID, strings.TrimSpace(personName),
	)
	if err != nil {
		return false, fmt.Errorf("remove birthday: %w", err)
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

// DueBirthdays returns birthdays matching month/day that haven't been wished in year yet.
func (s *Store) DueBirthdays(ctx context.Context, month, day, year int) ([]Birthday, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_jid, person_name, month, day, last_wished_year
		FROM birthdays
		WHERE month = ? AND day = ? AND last_wished_year < ?`,
		month, day, year,
	)
	if err != nil {
		return nil, fmt.Errorf("query due birthdays: %w", err)
	}
	defer rows.Close()

	return scanBirthdays(rows)
}

// MarkBirthdayWished records that a birthday shoutout was sent for year.
func (s *Store) MarkBirthdayWished(ctx context.Context, id int64, year int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE birthdays SET last_wished_year = ? WHERE id = ?`, year, id)
	return err
}

func scanBirthdays(rows *sql.Rows) ([]Birthday, error) {
	var list []Birthday
	for rows.Next() {
		var b Birthday
		if err := rows.Scan(&b.ID, &b.ChatJID, &b.PersonName, &b.Month, &b.Day, &b.LastWishedYear); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func normalizeListName(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if cleaned == "" {
		return "todo"
	}
	return cleaned
}
