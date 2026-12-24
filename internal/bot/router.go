package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"lucia/internal/agent"
	"lucia/internal/config"
	"lucia/internal/downloader"
	"lucia/internal/group"
	"lucia/internal/reminder"
)

// Messenger abstracts WhatsApp outbound operations so Router is easy to unit test.
type Messenger interface {
	SendText(ctx context.Context, chatJID, replyToID, replySenderJID, text string, mentions []string) error
	React(ctx context.Context, chatJID, senderJID, messageID, emoji string) error
	SendMedia(ctx context.Context, chatJID, replyToID, replySenderJID string, media downloader.Result) error
	GroupMembers(ctx context.Context, chatJID string) ([]string, error)
}

// IncomingMessage is a transport-independent snapshot of a WhatsApp message.
type IncomingMessage struct {
	ID             string
	ChatJID        string
	SenderJID      string
	SenderName     string
	IsGroup        bool
	IsFromMe       bool
	Text           string
	QuotedText     string
	IsBotMentioned bool
	IsReplyToBot   bool
}

// Router dispatches incoming WhatsApp messages to deterministic commands or the AI agent.
type Router struct {
	cfg        config.Config
	downloader *downloader.Downloader
	agent      *agent.Agent
	reminders  *reminder.Store
	groupStore *group.Store
	logger     *slog.Logger
}

// NewRouter constructs a message Router.
func NewRouter(
	cfg config.Config,
	dl *downloader.Downloader,
	ag *agent.Agent,
	reminders *reminder.Store,
	groupStore *group.Store,
	logger *slog.Logger,
) *Router {
	return &Router{
		cfg:        cfg,
		downloader: dl,
		agent:      ag,
		reminders:  reminders,
		groupStore: groupStore,
		logger:     logger,
	}
}

// Handle filters, parses, and executes a single incoming WhatsApp message.
func (r *Router) Handle(ctx context.Context, m Messenger, msg IncomingMessage) {
	if msg.IsFromMe {
		return
	}
	if !r.isChatAllowed(msg) {
		return
	}

	command, remainder := parseCommand(msg.Text)

	// Buffer regular chat messages so /summary can catch people up cleanly.
	if command == "" && r.groupStore != nil {
		sender := msg.SenderName
		if sender == "" {
			sender = msg.SenderJID
		}
		if err := r.groupStore.SaveMessage(ctx, msg.ChatJID, sender, msg.Text); err != nil {
			r.logger.Warn("failed to buffer group message", "error", err)
		}
	}

	switch command {
	case "/download", "/dl":
		r.handleDownload(ctx, m, msg, remainder, downloader.MediaVideo)
		return
	case "/audio", "/mp3":
		r.handleDownload(ctx, m, msg, remainder, downloader.MediaAudio)
		return
	case "/everyone", "/all":
		r.handleEveryone(ctx, m, msg, remainder)
		return
	case "/summary":
		prompt := "Summarize the recent messages in this chat into concise bullet points."
		if remainder != "" {
			prompt = fmt.Sprintf("Summarize the recent chat messages focusing on: %s", remainder)
		}
		r.handleAgent(ctx, m, msg, prompt)
		return
	case "/stop":
		r.handleStopAlarms(ctx, m, msg)
		return
	case "/groupid":
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, fmt.Sprintf("Chat JID: %s", msg.ChatJID), nil)
		return
	case "/help":
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, r.helpText(remainder), nil)
		return
	case "/remind", "/alarm", "/reminders", "/list", "/lists", "/split", "/balances", "/birthdays":
		r.handleAgent(ctx, m, msg, msg.Text)
		return
	}

	if r.shouldInvokeAgent(msg) {
		r.handleAgent(ctx, m, msg, msg.Text)
	}
}

func (r *Router) isChatAllowed(msg IncomingMessage) bool {
	if r.cfg.AllowAllGroups {
		return true
	}
	return r.cfg.AllowedGroups[msg.ChatJID]
}

func (r *Router) shouldInvokeAgent(msg IncomingMessage) bool {
	if msg.IsBotMentioned || msg.IsReplyToBot {
		return true
	}
	// In a direct message (1:1 chat), respond without requiring a mention.
	if !msg.IsGroup {
		return true
	}
	lowerText := strings.ToLower(msg.Text)
	lowerName := strings.ToLower(r.cfg.BotName)
	return strings.HasPrefix(lowerText, lowerName+" ") ||
		strings.HasPrefix(lowerText, lowerName+",") ||
		strings.HasPrefix(lowerText, lowerName+":")
}

func (r *Router) handleDownload(ctx context.Context, m Messenger, msg IncomingMessage, args string, mediaType downloader.MediaType) {
	targetURL := downloader.ExtractURL(args)
	if targetURL == "" {
		// Allow users to reply to a message containing a link with just "/download" or "/audio".
		targetURL = downloader.ExtractURL(msg.QuotedText)
	}
	if targetURL == "" {
		cmdName := "/download"
		if mediaType == downloader.MediaAudio {
			cmdName = "/audio"
		}
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID,
			fmt.Sprintf("Please provide a link: %s <url> (or reply to a link with %s).", cmdName, cmdName), nil)
		return
	}

	_ = m.React(ctx, msg.ChatJID, msg.SenderJID, msg.ID, "⏳")

	var (
		result downloader.Result
		err    error
	)
	if mediaType == downloader.MediaAudio {
		result, err = r.downloader.DownloadAudio(ctx, targetURL)
	} else {
		result, err = r.downloader.Download(ctx, targetURL)
	}
	if err != nil {
		r.logger.Warn("media download failed", "type", mediaType, "url", targetURL, "error", err)
		_ = m.React(ctx, msg.ChatJID, msg.SenderJID, msg.ID, "❌")
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, fmt.Sprintf("Could not download %s: %v", mediaType, err), nil)
		return
	}
	defer result.Cleanup()

	if err := m.SendMedia(ctx, msg.ChatJID, msg.ID, msg.SenderJID, result); err != nil {
		r.logger.Error("failed to send downloaded media", "type", mediaType, "error", err)
		_ = m.React(ctx, msg.ChatJID, msg.SenderJID, msg.ID, "❌")
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, fmt.Sprintf("Downloaded the %s, but failed to upload it to WhatsApp.", mediaType), nil)
		return
	}

	_ = m.React(ctx, msg.ChatJID, msg.SenderJID, msg.ID, "✅")
}

func (r *Router) handleEveryone(ctx context.Context, m Messenger, msg IncomingMessage, announcement string) {
	if !msg.IsGroup {
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, "/everyone only works in group chats.", nil)
		return
	}

	members, err := m.GroupMembers(ctx, msg.ChatJID)
	if err != nil {
		r.logger.Error("failed to fetch group members", "chat", msg.ChatJID, "error", err)
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, "Could not fetch group members right now.", nil)
		return
	}

	tags := formatMentionTags(members)
	body := strings.Join(tags, " ")
	if announcement != "" {
		body = announcement + "\n\n" + body
	}
	_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, body, members)
}

func (r *Router) handleStopAlarms(ctx context.Context, m Messenger, msg IncomingMessage) {
	stopped, err := r.reminders.StopActiveAlarms(ctx, msg.ChatJID)
	if err != nil {
		r.logger.Error("failed to stop alarms", "chat", msg.ChatJID, "error", err)
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, "Failed to stop alarms right now.", nil)
		return
	}

	reply := "No active alarms are ringing right now."
	if stopped > 0 {
		reply = fmt.Sprintf("Stopped %d active alarm(s).", stopped)
	}
	_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, reply, nil)
}

func (r *Router) handleAgent(ctx context.Context, m Messenger, msg IncomingMessage, prompt string) {
	reply, err := r.agent.Handle(ctx, agent.Input{
		ChatJID:    msg.ChatJID,
		SenderJID:  msg.SenderJID,
		SenderName: msg.SenderName,
		Text:       prompt,
	})
	if err != nil {
		r.logger.Error("agent request failed", "chat", msg.ChatJID, "error", err)
		_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, "Sorry, I hit an error processing that request.", nil)
		return
	}

	_ = m.SendText(ctx, msg.ChatJID, msg.ID, msg.SenderJID, reply, nil)
}

func (r *Router) helpText(topic string) string {
	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "download", "dl", "video", "audio", "mp3":
		return `*Video & Audio Downloads*
- /download <url> (or /dl <url>) — Download video from YouTube, TikTok, X, Facebook, Instagram, etc.
- /audio <url> (or /mp3 <url>) — Extract MP3 audio from a link.
- Tip: You can also reply to any message containing a link with just /download or /audio.`

	case "remind", "reminders", "alarm", "alarms":
		return `*Reminders & Alarms*
- /remind <what & when> — e.g. "/remind check the oven in 20 mins" or "/remind everyone team call tomorrow at 9am"
- /alarm <what & when> — Urgent alarm that keeps pinging until dismissed
- /reminders — List all active reminders & alarms
- /stop — Silence any ringing alarm
- Supports repeats: daily, weekly, or weekdays (Mon-Fri).`

	case "split", "expense", "expenses", "balances":
		return `*Split Bills & Balances*
- /split <details> — e.g. "/split I paid $60 for pizza with Alice, Bob, Charlie"
- /balances — See simplified who-owes-whom amounts
- Say "@` + r.cfg.BotName + ` settle all expenses" to reset balances to zero.`

	case "list", "lists", "todo":
		return `*Shared Group Lists*
- /list add <item> to <list> — e.g. "/list add milk to shopping" or "/list add Inception to movies"
- /list — Show all open lists (or "/list shopping" for one list)
- Say "@` + r.cfg.BotName + ` mark item #2 done" to check something off.`

	case "summary", "everyone", "birthdays", "birthday":
		return `*Group Utilities*
- /summary — Catch up on recent messages in bullet points (or "/summary dinner plans")
- /everyone <message> — Tag every member in the group
- /birthdays — View or add birthdays (e.g. "/birthdays add Sarah on March 14") for automatic 9 AM shoutouts.`

	default:
		return fmt.Sprintf(`*Hi, I'm %s!* Here's what I can do:

*Media*
- /download <url> — Download video (or reply to a link with /download)
- /audio <url> — Extract MP3 audio (or reply to a link with /audio)

*Reminders & Alarms*
- /remind <what & when> — Schedule a reminder (say "everyone" to tag all)
- /alarm <what & when> — Repeating alarm until /stop
- /reminders — View active reminders & alarms
- /stop — Silence a ringing alarm

*Group Productivity*
- /summary — Bullet-point recap of recent chat messages
- /everyone <msg> — Tag all group members
- /list — Shared lists (todo, shopping, movies, etc.)
- /split & /balances — Split bills and track who owes whom
- /birthdays — Track birthdays for 9 AM shoutouts

*Tips*
- Send /help <topic> for examples (download, reminders, split, list, summary).
- Mention @%s or reply to me in plain English — or ask me "how do I use you?" anytime.`, r.cfg.BotName, r.cfg.BotName)
	}
}

func parseCommand(text string) (string, string) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return "", trimmed
	}
	fields := strings.SplitN(trimmed, " ", 2)
	cmd := strings.ToLower(fields[0])
	if len(fields) == 2 {
		return cmd, strings.TrimSpace(fields[1])
	}
	return cmd, ""
}
