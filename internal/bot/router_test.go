package bot

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"lucia/internal/config"
	"lucia/internal/downloader"
	"lucia/internal/group"
	"lucia/internal/reminder"
)

type fakeMessenger struct {
	sentTexts    []string
	sentMentions [][]string
	reactions    []string
	members      []string
}

func (f *fakeMessenger) SendText(_ context.Context, _, _, _, text string, mentions []string) error {
	f.sentTexts = append(f.sentTexts, text)
	f.sentMentions = append(f.sentMentions, mentions)
	return nil
}

func (f *fakeMessenger) React(_ context.Context, _, _, _, emoji string) error {
	f.reactions = append(f.reactions, emoji)
	return nil
}

func (f *fakeMessenger) SendMedia(_ context.Context, _, _, _ string, _ downloader.Result) error {
	return nil
}

func (f *fakeMessenger) GroupMembers(_ context.Context, _ string) ([]string, error) {
	return f.members, nil
}

func TestRouter_IgnoresUnlistedGroups(t *testing.T) {
	cfg := config.Config{
		BotName:        "Lucia",
		AllowedGroups:  map[string]bool{"allowed@g.us": true},
		AllowAllGroups: false,
	}
	router := NewRouter(cfg, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	messenger := &fakeMessenger{}

	router.Handle(context.Background(), messenger, IncomingMessage{
		ID:      "msg-1",
		ChatJID: "other@g.us",
		IsGroup: true,
		Text:    "/help",
	})

	if len(messenger.sentTexts) != 0 {
		t.Fatalf("expected no reply for unlisted group, got %v", messenger.sentTexts)
	}
}

func TestRouter_HelpAndDownloadMissingURL(t *testing.T) {
	store, err := reminder.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	defer store.Close()

	groupStore, err := group.NewStore(":memory:")
	if err != nil {
		t.Fatalf("group.NewStore() error = %v", err)
	}
	defer groupStore.Close()

	cfg := config.Config{
		BotName:        "Lucia",
		AllowAllGroups: true,
	}
	router := NewRouter(cfg, nil, nil, store, groupStore, slog.New(slog.NewTextHandler(io.Discard, nil)))
	messenger := &fakeMessenger{
		members: []string{"111@s.whatsapp.net", "222@s.whatsapp.net"},
	}

	router.Handle(context.Background(), messenger, IncomingMessage{
		ID:      "msg-1",
		ChatJID: "group@g.us",
		IsGroup: true,
		Text:    "/help",
	})
	if len(messenger.sentTexts) != 1 || !strings.Contains(messenger.sentTexts[0], "/download") {
		t.Fatalf("expected help text mentioning /download, got %v", messenger.sentTexts)
	}

	router.Handle(context.Background(), messenger, IncomingMessage{
		ID:      "msg-2",
		ChatJID: "group@g.us",
		IsGroup: true,
		Text:    "/download",
	})
	if len(messenger.sentTexts) != 2 || !strings.Contains(messenger.sentTexts[1], "Please provide a link: /download") {
		t.Fatalf("expected missing URL prompt for /download, got %v", messenger.sentTexts)
	}

	router.Handle(context.Background(), messenger, IncomingMessage{
		ID:      "msg-3",
		ChatJID: "group@g.us",
		IsGroup: true,
		Text:    "/mp3",
	})
	if len(messenger.sentTexts) != 3 || !strings.Contains(messenger.sentTexts[2], "Please provide a link: /audio") {
		t.Fatalf("expected missing URL prompt for /mp3, got %v", messenger.sentTexts)
	}

	router.Handle(context.Background(), messenger, IncomingMessage{
		ID:      "msg-4",
		ChatJID: "group@g.us",
		IsGroup: true,
		Text:    "/everyone Dinner is ready!",
	})
	if len(messenger.sentTexts) != 4 || !strings.Contains(messenger.sentTexts[3], "Dinner is ready!") || len(messenger.sentMentions[3]) != 2 {
		t.Fatalf("expected /everyone to tag 2 members, got text=%q mentions=%v", messenger.sentTexts[3], messenger.sentMentions[3])
	}
}

func TestParseCommand(t *testing.T) {
	cmd, rest := parseCommand("/DOWNLOAD https://youtube.com/watch?v=123")
	if cmd != "/download" || rest != "https://youtube.com/watch?v=123" {
		t.Errorf("got (%q, %q), want (/download, https://youtube.com/watch?v=123)", cmd, rest)
	}
}
