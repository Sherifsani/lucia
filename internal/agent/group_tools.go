package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"lucia/internal/ai"
	"lucia/internal/group"
)

func groupToolDefinitions() []ai.ToolDefinition {
	return []ai.ToolDefinition{
		{
			Name:        "get_recent_messages",
			Description: "Fetch recent chat messages in this group to summarize what someone missed.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "Number of recent messages to fetch (default 60, max 200).",
					},
				},
			},
		},
		{
			Name:        "add_list_item",
			Description: "Add an item to a shared group list (e.g. todo, shopping, movies, trip).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"list_name": map[string]any{
						"type":        "string",
						"description": "Name of the list (defaults to 'todo').",
					},
					"item": map[string]any{
						"type":        "string",
						"description": "The item text to add.",
					},
				},
				"required": []string{"item"},
			},
		},
		{
			Name:        "get_list_items",
			Description: "Show open items from a specific group list, or all lists if list_name is omitted.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"list_name": map[string]any{
						"type":        "string",
						"description": "Optional list name filter (e.g. shopping, movies, todo).",
					},
				},
			},
		},
		{
			Name:        "complete_list_item",
			Description: "Mark a shared list item as completed by its numeric ID.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "Numeric ID of the list item.",
					},
				},
				"required": []string{"id"},
			},
		},
		{
			Name:        "add_expense",
			Description: "Record a shared group expense split evenly among participants.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"payer": map[string]any{
						"type":        "string",
						"description": "Name of the person who paid (defaults to the message sender).",
					},
					"amount": map[string]any{
						"type":        "number",
						"description": "Total amount paid (e.g. 60.50).",
					},
					"currency": map[string]any{
						"type":        "string",
						"description": "3-letter currency code (e.g. USD, EUR, NGN, GBP). Defaults to USD.",
					},
					"description": map[string]any{
						"type":        "string",
						"description": "What the expense was for (e.g. Pizza, Uber, Airbnb).",
					},
					"participants": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Names of everyone splitting the cost (include the payer if they share in it).",
					},
				},
				"required": []string{"amount", "description", "participants"},
			},
		},
		{
			Name:        "get_balances",
			Description: "Calculate simplified who-owes-whom balances for all unsettled group expenses.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "settle_expenses",
			Description: "Mark all open expenses in this group as settled (resets balances to zero).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "add_birthday",
			Description: "Save a group member's birthday for automatic morning shoutouts.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"person_name": map[string]any{
						"type":        "string",
						"description": "Name of the person.",
					},
					"month": map[string]any{
						"type":        "integer",
						"description": "Birth month (1-12).",
					},
					"day": map[string]any{
						"type":        "integer",
						"description": "Birth day of month (1-31).",
					},
				},
				"required": []string{"person_name", "month", "day"},
			},
		},
		{
			Name:        "list_birthdays",
			Description: "List all saved birthdays in this group.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "remove_birthday",
			Description: "Remove a saved birthday by person name.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"person_name": map[string]any{
						"type":        "string",
						"description": "Name of the person to remove.",
					},
				},
				"required": []string{"person_name"},
			},
		},
	}
}

func (a *Agent) dispatchGroupTool(ctx context.Context, input Input, call ai.ToolCall) (string, error) {
	if a.groupStore == nil {
		return "", fmt.Errorf("group features are not enabled")
	}

	switch call.Name {
	case "get_recent_messages":
		return a.toolGetRecentMessages(ctx, input.ChatJID, call.Input)
	case "add_list_item":
		return a.toolAddListItem(ctx, input, call.Input)
	case "get_list_items":
		return a.toolGetListItems(ctx, input.ChatJID, call.Input)
	case "complete_list_item":
		return a.toolCompleteListItem(ctx, input.ChatJID, call.Input)
	case "add_expense":
		return a.toolAddExpense(ctx, input, call.Input)
	case "get_balances":
		return a.toolGetBalances(ctx, input.ChatJID)
	case "settle_expenses":
		return a.toolSettleExpenses(ctx, input.ChatJID)
	case "add_birthday":
		return a.toolAddBirthday(ctx, input.ChatJID, call.Input)
	case "list_birthdays":
		return a.toolListBirthdays(ctx, input.ChatJID)
	case "remove_birthday":
		return a.toolRemoveBirthday(ctx, input.ChatJID, call.Input)
	default:
		return "", fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (a *Agent) toolGetRecentMessages(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(rawArgs, &args)
	if args.Limit <= 0 {
		args.Limit = 60
	}

	msgs, err := a.groupStore.RecentMessages(ctx, chatJID, args.Limit)
	if err != nil {
		return "", err
	}
	if len(msgs) == 0 {
		return "No recent messages recorded in this chat yet.", nil
	}

	var b strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&b, "[%s] %s: %s\n", m.CreatedAt.In(a.location).Format("15:04"), m.SenderName, m.Text)
	}
	return strings.TrimSpace(b.String()), nil
}

func (a *Agent) toolAddListItem(ctx context.Context, input Input, rawArgs json.RawMessage) (string, error) {
	var args struct {
		ListName string `json:"list_name"`
		Item     string `json:"item"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid add_list_item arguments: %w", err)
	}
	if strings.TrimSpace(args.Item) == "" {
		return "", fmt.Errorf("list item cannot be empty")
	}

	created, err := a.groupStore.AddListItem(ctx, input.ChatJID, args.ListName, args.Item, input.SenderName)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Added #%d to [%s]: %s", created.ID, created.ListName, created.Item), nil
}

func (a *Agent) toolGetListItems(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args struct {
		ListName string `json:"list_name"`
	}
	_ = json.Unmarshal(rawArgs, &args)

	items, err := a.groupStore.GetListItems(ctx, chatJID, args.ListName)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "No open items found.", nil
	}

	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, "#%d [%s] %s (by %s)\n", item.ID, item.ListName, item.Item, item.AddedBy)
	}
	return strings.TrimSpace(b.String()), nil
}

func (a *Agent) toolCompleteListItem(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid complete_list_item arguments: %w", err)
	}
	done, err := a.groupStore.CompleteListItem(ctx, chatJID, args.ID)
	if err != nil {
		return "", err
	}
	if !done {
		return fmt.Sprintf("No open list item found with ID #%d.", args.ID), nil
	}
	return fmt.Sprintf("Completed list item #%d.", args.ID), nil
}

func (a *Agent) toolAddExpense(ctx context.Context, input Input, rawArgs json.RawMessage) (string, error) {
	var args struct {
		Payer        string   `json:"payer"`
		Amount       float64  `json:"amount"`
		Currency     string   `json:"currency"`
		Description  string   `json:"description"`
		Participants []string `json:"participants"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid add_expense arguments: %w", err)
	}
	if args.Amount <= 0 {
		return "", fmt.Errorf("expense amount must be greater than zero")
	}
	if len(args.Participants) == 0 {
		return "", fmt.Errorf("participants list cannot be empty")
	}
	payer := strings.TrimSpace(args.Payer)
	if payer == "" {
		payer = input.SenderName
	}

	created, err := a.groupStore.AddExpense(ctx, group.Expense{
		ChatJID:      input.ChatJID,
		Payer:        payer,
		AmountCents:  int64(math.Round(args.Amount * 100)),
		Currency:     args.Currency,
		Description:  args.Description,
		Participants: args.Participants,
	})
	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"Recorded expense #%d: %s paid %s for %s (split %d ways: %s).",
		created.ID,
		created.Payer,
		group.FormatAmount(created.AmountCents, created.Currency),
		created.Description,
		len(created.Participants),
		strings.Join(created.Participants, ", "),
	), nil
}

func (a *Agent) toolGetBalances(ctx context.Context, chatJID string) (string, error) {
	expenses, err := a.groupStore.UnsettledExpenses(ctx, chatJID)
	if err != nil {
		return "", err
	}
	if len(expenses) == 0 {
		return "All expenses are settled — nobody owes anything!", nil
	}

	transfers := group.CalculateSettlements(expenses)
	if len(transfers) == 0 {
		return "All balances cancel out to zero!", nil
	}

	var b strings.Builder
	for _, tr := range transfers {
		fmt.Fprintf(&b, "- %s owes %s %s\n", tr.From, tr.To, group.FormatAmount(tr.AmountCents, tr.Currency))
	}
	return strings.TrimSpace(b.String()), nil
}

func (a *Agent) toolSettleExpenses(ctx context.Context, chatJID string) (string, error) {
	count, err := a.groupStore.SettleExpenses(ctx, chatJID)
	if err != nil {
		return "", err
	}
	if count == 0 {
		return "There were no open expenses to settle.", nil
	}
	return fmt.Sprintf("Settled %d open expense(s). All balances are now zero.", count), nil
}

func (a *Agent) toolAddBirthday(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args struct {
		PersonName string `json:"person_name"`
		Month      int    `json:"month"`
		Day        int    `json:"day"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid add_birthday arguments: %w", err)
	}
	b, err := a.groupStore.UpsertBirthday(ctx, chatJID, args.PersonName, args.Month, args.Day)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Saved birthday for %s: %s %d.", b.PersonName, time.Month(b.Month).String(), b.Day), nil
}

func (a *Agent) toolListBirthdays(ctx context.Context, chatJID string) (string, error) {
	list, err := a.groupStore.ListBirthdays(ctx, chatJID)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "No birthdays saved for this group yet.", nil
	}

	var b strings.Builder
	for _, item := range list {
		fmt.Fprintf(&b, "- %s: %s %d\n", item.PersonName, time.Month(item.Month).String(), item.Day)
	}
	return strings.TrimSpace(b.String()), nil
}

func (a *Agent) toolRemoveBirthday(ctx context.Context, chatJID string, rawArgs json.RawMessage) (string, error) {
	var args struct {
		PersonName string `json:"person_name"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid remove_birthday arguments: %w", err)
	}
	removed, err := a.groupStore.RemoveBirthday(ctx, chatJID, args.PersonName)
	if err != nil {
		return "", err
	}
	if !removed {
		return fmt.Sprintf("No birthday found for %q.", args.PersonName), nil
	}
	return fmt.Sprintf("Removed birthday for %s.", args.PersonName), nil
}
