package reminder

import (
	"context"
	"testing"
	"time"
)

func TestStore_Lifecycle(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	created, err := store.Create(ctx, Reminder{
		ChatJID:     "12345@g.us",
		CreatorJID:  "111@s.whatsapp.net",
		MentionJIDs: []string{"111@s.whatsapp.net"},
		Message:     "Take out the trash",
		TriggerAt:   now.Add(-1 * time.Minute),
		Recurrence:  RecurrenceNone,
		IsAlarm:     true,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected non-zero ID")
	}

	due, err := store.DueReminders(ctx, now)
	if err != nil {
		t.Fatalf("DueReminders() error = %v", err)
	}
	if len(due) != 1 || due[0].ID != created.ID {
		t.Fatalf("expected 1 due reminder, got %+v", due)
	}

	// Transition alarm into nudging state, then stop it.
	if err := store.MarkNudging(ctx, created.ID, 1, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("MarkNudging() error = %v", err)
	}

	stopped, err := store.StopActiveAlarms(ctx, "12345@g.us")
	if err != nil {
		t.Fatalf("StopActiveAlarms() error = %v", err)
	}
	if stopped != 1 {
		t.Fatalf("expected 1 stopped alarm, got %d", stopped)
	}

	active, err := store.ListActiveByChat(ctx, "12345@g.us")
	if err != nil {
		t.Fatalf("ListActiveByChat() error = %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("expected 0 active reminders after stopping, got %d", len(active))
	}
}

func TestReminder_NextOccurrence_WeekdaysSkipsWeekend(t *testing.T) {
	// Friday 2026-12-25 08:00 UTC -> next weekday should be Monday 2026-12-28 08:00 UTC.
	friday := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	r := Reminder{
		TriggerAt:  friday,
		Recurrence: RecurrenceWeekdays,
	}

	next, ok := r.NextOccurrence(time.UTC)
	if !ok {
		t.Fatal("expected recurrence to produce a next occurrence")
	}
	want := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Errorf("got %s, want %s", next, want)
	}
}
