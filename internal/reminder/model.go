package reminder

import (
	"fmt"
	"strings"
	"time"
)

// Status tracks the lifecycle of a reminder or alarm.
type Status string

const (
	StatusPending   Status = "pending"
	StatusNudging   Status = "nudging"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
)

// Recurrence describes how often a reminder repeats after firing.
type Recurrence string

const (
	RecurrenceNone     Recurrence = "none"
	RecurrenceDaily    Recurrence = "daily"
	RecurrenceWeekly   Recurrence = "weekly"
	RecurrenceWeekdays Recurrence = "weekdays"
)

// Reminder represents a persisted reminder or alarm in a WhatsApp chat.
type Reminder struct {
	ID          int64
	ChatJID     string
	CreatorJID  string
	MentionJIDs []string
	MentionAll  bool
	Message     string
	TriggerAt   time.Time
	Recurrence  Recurrence
	IsAlarm     bool
	NudgesSent  int
	NextNudgeAt *time.Time
	Status      Status
	CreatedAt   time.Time
}

// ParseRecurrence normalizes a recurrence string into a valid Recurrence value.
func ParseRecurrence(raw string) (Recurrence, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "none", "once":
		return RecurrenceNone, nil
	case "daily":
		return RecurrenceDaily, nil
	case "weekly":
		return RecurrenceWeekly, nil
	case "weekdays":
		return RecurrenceWeekdays, nil
	default:
		return "", fmt.Errorf("unsupported recurrence %q (use none, daily, weekly, or weekdays)", raw)
	}
}

// NextOccurrence calculates the next trigger time in UTC for recurring reminders.
// It preserves local wall-clock time across daylight saving transitions.
func (r Reminder) NextOccurrence(loc *time.Location) (time.Time, bool) {
	local := r.TriggerAt.In(loc)

	switch r.Recurrence {
	case RecurrenceDaily:
		return local.AddDate(0, 0, 1).UTC(), true
	case RecurrenceWeekly:
		return local.AddDate(0, 0, 7).UTC(), true
	case RecurrenceWeekdays:
		next := local.AddDate(0, 0, 1)
		for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
			next = next.AddDate(0, 0, 1)
		}
		return next.UTC(), true
	default:
		return time.Time{}, false
	}
}
