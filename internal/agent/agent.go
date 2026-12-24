package agent

import (
	"context"
	"fmt"
	"time"

	"lucia/internal/ai"
	"lucia/internal/group"
	"lucia/internal/reminder"
)

const maxToolRounds = 5

// Input carries the conversational context for a single user request.
type Input struct {
	ChatJID    string
	SenderJID  string
	SenderName string
	Text       string
}

// Agent coordinates the AI provider with reminder and group productivity tools.
type Agent struct {
	provider   ai.Provider
	store      *reminder.Store
	groupStore *group.Store
	botName    string
	location   *time.Location
	tzName     string
	nowFunc    func() time.Time
}

// New creates an Agent wired to an AI provider, reminder store, and group productivity store.
func New(
	provider ai.Provider,
	store *reminder.Store,
	groupStore *group.Store,
	botName string,
	location *time.Location,
	tzName string,
) *Agent {
	return &Agent{
		provider:   provider,
		store:      store,
		groupStore: groupStore,
		botName:    botName,
		location:   location,
		tzName:     tzName,
		nowFunc:    time.Now,
	}
}

// Handle runs the tool-calling loop and returns the final reply for WhatsApp.
func (a *Agent) Handle(ctx context.Context, input Input) (string, error) {
	messages := []ai.Message{
		{
			Role: ai.RoleUser,
			Text: formatUserPrompt(input),
		},
	}

	req := ai.Request{
		SystemPrompt: a.buildSystemPrompt(),
		Tools:        toolDefinitions(),
	}

	for range maxToolRounds {
		req.Messages = messages
		resp, err := a.provider.Complete(ctx, req)
		if err != nil {
			return "", fmt.Errorf("ai completion failed: %w", err)
		}

		if !resp.HasToolCalls() {
			if resp.Text == "" {
				return "Done!", nil
			}
			return resp.Text, nil
		}

		messages = append(messages, ai.Message{
			Role:      ai.RoleAssistant,
			Text:      resp.Text,
			ToolCalls: resp.ToolCalls,
		})

		results := a.executeToolCalls(ctx, input, resp.ToolCalls)
		messages = append(messages, ai.Message{
			Role:        ai.RoleUser,
			ToolResults: results,
		})
	}

	return "I hit my tool step limit while handling that request. Please try rephrasing.", nil
}

func (a *Agent) buildSystemPrompt() string {
	now := a.nowFunc().In(a.location)
	return fmt.Sprintf(
		`You are %s, a concise, helpful WhatsApp group chat assistant.
Current date and time: %s (%s, %s).

Guidelines:
- Keep replies short and readable for WhatsApp (plain text or light *bold* headings).
- Use the provided tools for reminders/alarms, shared lists (todo, shopping, movies, etc.), split expenses/balances, birthdays, and catching up on recent chat messages.
- When a user asks to remind "everyone" or "the group", set mention_all=true on create_reminder.
- When a user asks for an "alarm" (e.g. wake up, urgent ping), set is_alarm=true so it nudges repeatedly until stopped.
- Convert relative times like "in 20 mins" or "tomorrow at 9am" into RFC3339 timestamps with the current timezone offset.
- If a user asks how to use you or what you can do, give a clear, friendly overview with 1-line examples of your commands: /download <url>, /audio <url>, /remind, /alarm, /reminders, /stop, /summary, /everyone, /list, /split, /balances, /birthdays, and /help <topic>.
- If a user asks to download a video, tell them to use: /download <url> (or reply to a link with /download). For MP3 audio only, tell them to use: /audio <url> or /mp3 <url>.`,
		a.botName,
		now.Format(time.RFC3339),
		now.Weekday().String(),
		a.tzName,
	)
}

func formatUserPrompt(input Input) string {
	if input.SenderName != "" {
		return fmt.Sprintf("[%s]: %s", input.SenderName, input.Text)
	}
	return input.Text
}
