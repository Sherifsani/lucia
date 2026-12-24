package group

import (
	"context"
	"testing"
)

func TestStore_MessagesListsAndBirthdays(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	chat := "group@g.us"

	// 1. Chat history buffer
	_ = store.SaveMessage(ctx, chat, "Alice", "Hey everyone!")
	_ = store.SaveMessage(ctx, chat, "Bob", "Dinner at 7pm?")
	msgs, err := store.RecentMessages(ctx, chat, 10)
	if err != nil {
		t.Fatalf("RecentMessages() error = %v", err)
	}
	if len(msgs) != 2 || msgs[0].SenderName != "Alice" || msgs[1].SenderName != "Bob" {
		t.Fatalf("unexpected messages: %+v", msgs)
	}

	// 2. Shared lists
	item, err := store.AddListItem(ctx, chat, "shopping", "Milk", "Alice")
	if err != nil {
		t.Fatalf("AddListItem() error = %v", err)
	}
	items, err := store.GetListItems(ctx, chat, "shopping")
	if err != nil || len(items) != 1 || items[0].Item != "Milk" {
		t.Fatalf("unexpected list items: %+v, err=%v", items, err)
	}
	completed, err := store.CompleteListItem(ctx, chat, item.ID)
	if err != nil || !completed {
		t.Fatalf("CompleteListItem() = %v, err=%v", completed, err)
	}

	// 3. Birthdays
	_, err = store.UpsertBirthday(ctx, chat, "Charlie", 12, 25)
	if err != nil {
		t.Fatalf("UpsertBirthday() error = %v", err)
	}
	due, err := store.DueBirthdays(ctx, 12, 25, 2026)
	if err != nil || len(due) != 1 || due[0].PersonName != "Charlie" {
		t.Fatalf("unexpected due birthdays: %+v, err=%v", due, err)
	}
	if err := store.MarkBirthdayWished(ctx, due[0].ID, 2026); err != nil {
		t.Fatalf("MarkBirthdayWished() error = %v", err)
	}
	dueAgain, _ := store.DueBirthdays(ctx, 12, 25, 2026)
	if len(dueAgain) != 0 {
		t.Fatalf("expected 0 due birthdays after marking wished, got %d", len(dueAgain))
	}
}

func TestCalculateSettlements(t *testing.T) {
	expenses := []Expense{
		{
			Payer:        "Alice",
			AmountCents:  6000, // $60 split 3 ways = $20 each
			Currency:     "USD",
			Description:  "Pizza",
			Participants: []string{"Alice", "Bob", "Charlie"},
		},
		{
			Payer:        "Bob",
			AmountCents:  3000, // $30 split 3 ways = $10 each
			Currency:     "USD",
			Description:  "Drinks",
			Participants: []string{"Alice", "Bob", "Charlie"},
		},
	}

	// Net: Alice +30, Bob 0, Charlie -30 -> Charlie pays Alice $30.00.
	transfers := CalculateSettlements(expenses)
	if len(transfers) != 1 {
		t.Fatalf("expected 1 transfer, got %+v", transfers)
	}
	tr := transfers[0]
	if tr.From != "Charlie" || tr.To != "Alice" || tr.AmountCents != 3000 || tr.Currency != "USD" {
		t.Errorf("unexpected transfer: %+v", tr)
	}
}
