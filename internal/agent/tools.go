package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"lucia/internal/ai"
	"lucia/internal/reminder"
)

func toolDefinitions() []ai.ToolDefinition {
	tools := []ai.ToolDefinition{
		{
			Name:        "create_reminder",
			Description: "Schedule a new reminder or repeating alarm for this WhatsApp chat.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"message": map[string]any{
						"type":        "string",
						"description": "What to remind the user or group about.",
					},
					"trigger_at": map[string]any{
						"type":        "string",
						"description": "Exact trigger timestamp in RFC3339 format (e.g. 2026-12-25T09:00:00+01:00).",
					},
					"is_alarm": map[string]any{
						"type":        "boolean",
						"description": "Set true for urgent alarms that nudge repeatedly until stopped.",
					},
					"mention_all": map[string]any{
						"type":        "boolean",
						"description": "Set true to tag every member of the group when the reminder fires.",
					},
					"recurrence": map[string]any{
						"type":        "string",
						"enum":        []string{"none", "daily", "weekly", "weekdays"},
						"description": "Optional repeat schedule.",
					},
				},
				"required": []string{"message", "trigger_at"},
			},
		},
		{
			Name:        "list_reminders",
			Description: "List all active reminders and alarms scheduled for this chat.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "cancel_reminder",
			Description: "Cancel an active reminder or alarm by its numeric ID.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "The numeric ID of the reminder to cancel.",
					},
				},
				"required": []string{"id"},
			},
		},
		{
			Name:        "stop_alarms",
			Description: "Stop any currently ringing/nudging alarms in this chat.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
	return append(tools, groupToolDefinitions()...)
}

func (a *Agent) executeToolCalls(ctx context.Context, input Input, calls []ai.ToolCall) []ai.ToolResult {
	results := make([]ai.ToolResult, 0, len(calls))
	for _, call := range calls {
		content, err := a.dispatchTool(ctx, input, call)
		if err != nil {
			results = append(results, ai.ToolResult{
				ToolCallID: call.ID,
				Content:    err.Error(),
				IsError:    true,
			})
			continue
		}
		results = append(results, ai.ToolResult{
			ToolCallID: call.ID,
			Content:    content,
		})
	}
	return results
}

func (a *Agent) dispatchTool(ctx context.Context, input Input, call ai.ToolCall) (string, error) {
	switch call.Name {
	case "create_reminder":
		return a.toolCreateReminder(ctx, input, call.Input)
	case "list_reminders":
		return a.toolListReminders(ctx, input.ChatJID)
	case "cancel_reminder":
		return a.toolCancelReminder(ctx, input.ChatJID, call.Input)
	case "stop_alarms":
		return a.toolStopAlarms(ctx, input.ChatJID)
	default:
		return a.dispatchGroupTool(ctx, input, call)
	}
}

type createReminderArgs struct {
	Message    string `json:"message"`
	TriggerAt  string `json:"trigger_at"`
	IsAlarm    bool   `json:"is_alarm"`
	MentionAll bool   `json:"mention_all"`
	Recurrence string `json:"recurrence"`
}

func (a *Agent) toolCreateReminder(ctx context.Context, input Input, rawArgs json.RawMessage) (string, error) {
	var args createReminderArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid create_reminder arguments: %w", err)
	}
	if strings.TrimSpace(args.Message) == "" {
		return "", fmt.Errorf("reminder message cannot be empty")
	}

	triggerAt, err := time.Parse(time.RFC3339, args.TriggerAt)
	if err != nil {
		return "", fmt.Errorf("trigger_at must be valid RFC3339: %w", err)
	}
	if triggerAt.Before(a.nowFunc().Add(-1 * time.Minute)) {
		return "", fmt.Errorf("trigger_at %s is in the past", args.TriggerAt)
	}

	recurrence, err := reminder.ParseRecurrence(args.Recurrence)
	if err != nil {
		return "", err
	}

	mentions := []string{}
	if input.SenderJID != "" {
		mentions = append(mentions, input.SenderJID)
	}

	created, err := a.store.Create(ctx, reminder.Reminder{
		ChatJID:     input.ChatJID,
		CreatorJID:  input.SenderJID,
		MentionJIDs: mentions,
		MentionAll:  args.MentionAll,
		Message:     strings.TrimSpace(args.Message),
		TriggerAt:   triggerAt,
		Recurrence:  recurrence,
		IsAlarm:     args.IsAlarm,
	})
	if err != nil {
		return "", fmt.Errorf("save reminder: %w", err)
	}

	kind := "Reminder"
	if created.IsAlarm {
		kind = "Alarm"
	}
	return fmt.Sprintf(
		"%s #%d scheduled for %s (%s): %s",
		kind,
		created.ID,
		created.TriggerAt.In(a.location).Format("Mon 02 Jan 2006 15:04 MST"),
		created.Recurrence,
		created.Message,
	), nil
}

func (a *Agent) toolListReminders(ctx context.Context, chatJID string) (string, error) {
	items, err := a.store.ListActiveByChat(ctx, chatJID)
	if err != nil {
		return "", fmt.Errorf("list reminders: %w", err)
	}
	if len(items) == 0 {
		return "No active reminders or alarms in this chat.", nil
	}

	var b strings.Builder
	for _, item := range items {
		kind := "Reminder"
		if item.IsAlarm {
			kind = "Alarm"
		}
		fmt.Fprintf(
			&b,
			"#%d [%s, %s] %s — %s\n",
			item.ID,
			kind,
			item.Recurrence,
			item.TriggerAt.In(a.location).Format("Mon 02 Jan 15:04 MST"),
			item.Message,
		)
	}
	return strings.TrimSpace(b.String()), nil
}

type cancelReminderArgs struct {
	ID int64 `json:"id"`
}

func (a *Agent) toolCancelReminder(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args cancelReminderArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid cancel_reminder arguments: %w", err)
	}
	cancelled, err := a.store.Cancel(ctx, chatJID, args.ID)
	if err != nil {
		return "", fmt.Errorf("cancel reminder: %w", err)
	}
	if !cancelled {
		return fmt.Sprintf("No active reminder found with ID #%d in this chat.", args.ID), nil
	}
	return fmt.Sprintf("Cancelled reminder #%d.", args.ID), nil
}

func (a *Agent) toolStopAlarms(ctx context.Context, chatJID string) (string, error) {
	stopped, err := a.store.StopActiveAlarms(ctx, chatJID)
	if err != nil {
		return "", fmt.Errorf("stop alarms: %w", err)
	}
	if stopped == 0 {
		return "There are no ringing alarms right now.", nil
	}
	return fmt.Sprintf("Stopped %d active alarm(s).", stopped), nil
}
