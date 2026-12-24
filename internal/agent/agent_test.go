package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"lucia/internal/ai"
	"lucia/internal/reminder"
)

type stubProvider struct {
	responses []ai.Response
	callCount int
}

func (s *stubProvider) Name() string { return "stub" }

func (s *stubProvider) Complete(_ context.Context, _ ai.Request) (ai.Response, error) {
	resp := s.responses[s.callCount]
	s.callCount++
	return resp, nil
}

func TestAgent_Handle_ExecutesCreateReminderTool(t *testing.T) {
	store, err := reminder.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	defer store.Close()

	fixedNow := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	toolInput, _ := json.Marshal(map[string]any{
		"message":    "Join team call",
		"trigger_at": "2026-12-25T09:00:00Z",
		"is_alarm":   false,
		"recurrence": "none",
	})

	provider := &stubProvider{
		responses: []ai.Response{
			{
				ToolCalls: []ai.ToolCall{
					{ID: "call_1", Name: "create_reminder", Input: toolInput},
				},
			},
			{
				Text: "Got it! I'll remind you to join the team call tomorrow at 09:00 UTC.",
			},
		},
	}

	ag := New(provider, store, nil, "Lucia", time.UTC, "UTC")
	ag.nowFunc = func() time.Time { return fixedNow }

	reply, err := ag.Handle(context.Background(), Input{
		ChatJID:    "group@g.us",
		SenderJID:  "user@s.whatsapp.net",
		SenderName: "Alex",
		Text:       "Remind me to join team call tomorrow at 9am",
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if reply == "" {
		t.Fatal("expected non-empty reply")
	}

	items, err := store.ListActiveByChat(context.Background(), "group@g.us")
	if err != nil {
		t.Fatalf("ListActiveByChat() error = %v", err)
	}
	if len(items) != 1 || items[0].Message != "Join team call" {
		t.Fatalf("expected 1 saved reminder, got %+v", items)
	}
}
