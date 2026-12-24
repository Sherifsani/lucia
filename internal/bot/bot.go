package bot

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"

	"lucia/internal/config"
	"lucia/internal/downloader"
	"lucia/internal/group"
	"lucia/internal/reminder"
)

// Client wraps whatsmeow and implements reminder.Notifier and Messenger.
type Client struct {
	wa     *whatsmeow.Client
	router *Router
	logger *slog.Logger
}

// NewClient initializes the SQLite-backed whatsmeow client and attaches the router.
func NewClient(ctx context.Context, cfg config.Config, router *Router, logger *slog.Logger) (*Client, error) {
	dbPath := filepath.Join(cfg.DataDir, "whatsapp.db")
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)

	dbLog := waLog.Stdout("WA-DB", "WARN", true)
	container, err := sqlstore.New(ctx, "sqlite", dsn, dbLog)
	if err != nil {
		return nil, fmt.Errorf("open whatsapp session store: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("load whatsapp device store: %w", err)
	}

	clientLog := waLog.Stdout("WA", "WARN", true)
	waClient := whatsmeow.NewClient(deviceStore, clientLog)

	c := &Client{
		wa:     waClient,
		router: router,
		logger: logger,
	}

	waClient.AddEventHandler(c.handleEvent)
	return c, nil
}

// Connect establishes the WhatsApp session, printing a terminal QR code on first run.
func (c *Client) Connect(ctx context.Context) error {
	if c.wa.Store.ID != nil {
		return c.wa.Connect()
	}

	qrChan, err := c.wa.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("request QR channel: %w", err)
	}
	if err := c.wa.Connect(); err != nil {
		return fmt.Errorf("connect whatsapp client: %w", err)
	}

	for evt := range qrChan {
		if evt.Event == "code" {
			fmt.Println("\nScan this QR code with WhatsApp (Linked Devices -> Link a Device):")
			qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
		} else {
			c.logger.Info("whatsapp login event", "event", evt.Event)
		}
	}
	return nil
}

// Disconnect gracefully closes the WhatsApp WebSocket connection.
func (c *Client) Disconnect() {
	c.wa.Disconnect()
}

// BotJID returns the logged-in bot's user JID (without device suffix).
func (c *Client) BotJID() types.JID {
	if c.wa.Store.ID == nil {
		return types.EmptyJID
	}
	return c.wa.Store.ID.ToNonAD()
}

func (c *Client) handleEvent(raw any) {
	msgEvt, ok := raw.(*events.Message)
	if !ok {
		return
	}

	incoming := extractIncomingMessage(msgEvt, c.BotJID())
	if incoming.Text == "" {
		return
	}

	// Process each message in its own goroutine so downloads or LLM calls never block the event loop.
	go c.router.Handle(context.Background(), c, incoming)
}

// SendText replies to a message (or sends a standalone message if replyToID is empty).
func (c *Client) SendText(ctx context.Context, chatJID, replyToID, replySenderJID, text string, mentions []string) error {
	target, err := types.ParseJID(chatJID)
	if err != nil {
		return fmt.Errorf("parse chat JID %q: %w", chatJID, err)
	}

	var contextInfo *waE2E.ContextInfo
	if replyToID != "" || len(mentions) > 0 {
		contextInfo = &waE2E.ContextInfo{
			MentionedJID: mentions,
		}
		if replyToID != "" {
			contextInfo.StanzaID = proto.String(replyToID)
			contextInfo.Participant = proto.String(replySenderJID)
		}
	}

	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: contextInfo,
		},
	}

	_, err = c.wa.SendMessage(ctx, target, msg)
	return err
}

// React sends an emoji reaction to a specific message.
func (c *Client) React(ctx context.Context, chatJID, senderJID, messageID, emoji string) error {
	chat, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}
	sender, err := types.ParseJID(senderJID)
	if err != nil {
		return err
	}
	reaction := c.wa.BuildReaction(chat, sender, types.MessageID(messageID), emoji)
	_, err = c.wa.SendMessage(ctx, chat, reaction)
	return err
}

// SendMedia uploads a downloaded video or audio file and sends it inline or as a document.
func (c *Client) SendMedia(ctx context.Context, chatJID, replyToID, replySenderJID string, media downloader.Result) error {
	target, err := types.ParseJID(chatJID)
	if err != nil {
		return fmt.Errorf("parse chat JID %q: %w", chatJID, err)
	}

	data, err := os.ReadFile(media.FilePath)
	if err != nil {
		return fmt.Errorf("read downloaded media: %w", err)
	}

	var contextInfo *waE2E.ContextInfo
	if replyToID != "" {
		contextInfo = &waE2E.ContextInfo{
			StanzaID:    proto.String(replyToID),
			Participant: proto.String(replySenderJID),
		}
	}

	mimeType := "video/mp4"
	if media.MediaType == downloader.MediaAudio {
		mimeType = "audio/mpeg"
	}

	if media.SendAsDocument {
		return c.sendAsDocument(ctx, target, data, media.FileName, mimeType, contextInfo)
	}
	if media.MediaType == downloader.MediaAudio {
		return c.sendAsAudio(ctx, target, data, contextInfo)
	}
	return c.sendAsVideo(ctx, target, data, contextInfo)
}

func (c *Client) sendAsAudio(ctx context.Context, target types.JID, data []byte, ctxInfo *waE2E.ContextInfo) error {
	uploaded, err := c.wa.Upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("upload audio to whatsapp: %w", err)
	}

	msg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Mimetype:      proto.String("audio/mpeg"),
			PTT:           proto.Bool(false),
			ContextInfo:   ctxInfo,
		},
	}

	_, err = c.wa.SendMessage(ctx, target, msg)
	return err
}

func (c *Client) sendAsVideo(ctx context.Context, target types.JID, data []byte, ctxInfo *waE2E.ContextInfo) error {
	uploaded, err := c.wa.Upload(ctx, data, whatsmeow.MediaVideo)
	if err != nil {
		return fmt.Errorf("upload video to whatsapp: %w", err)
	}

	msg := &waE2E.Message{
		VideoMessage: &waE2E.VideoMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Mimetype:      proto.String("video/mp4"),
			ContextInfo:   ctxInfo,
		},
	}

	_, err = c.wa.SendMessage(ctx, target, msg)
	return err
}

func (c *Client) sendAsDocument(ctx context.Context, target types.JID, data []byte, fileName, mimeType string, ctxInfo *waE2E.ContextInfo) error {
	uploaded, err := c.wa.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return fmt.Errorf("upload document to whatsapp: %w", err)
	}

	msg := &waE2E.Message{
		DocumentMessage: &waE2E.DocumentMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Mimetype:      proto.String(mimeType),
			FileName:      proto.String(fileName),
			Caption:       proto.String("Sent as document because file size exceeds WhatsApp's inline media limit."),
			ContextInfo:   ctxInfo,
		},
	}

	_, err = c.wa.SendMessage(ctx, target, msg)
	return err
}

// GroupMembers returns the non-AD user JIDs of all participants in a WhatsApp group.
func (c *Client) GroupMembers(ctx context.Context, chatJID string) ([]string, error) {
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return nil, fmt.Errorf("parse group JID %q: %w", chatJID, err)
	}
	info, err := c.wa.GetGroupInfo(ctx, jid)
	if err != nil {
		return nil, fmt.Errorf("fetch group info: %w", err)
	}

	members := make([]string, 0, len(info.Participants))
	for _, p := range info.Participants {
		members = append(members, p.JID.ToNonAD().String())
	}
	return members, nil
}

// NotifyReminder implements reminder.Notifier to deliver scheduled reminders and alarms.
func (c *Client) NotifyReminder(ctx context.Context, r reminder.Reminder, nudgeNumber int) error {
	var header string
	if r.IsAlarm {
		header = fmt.Sprintf("ALARM #%d (ping %d): %s\nReply /stop to dismiss.", r.ID, nudgeNumber, r.Message)
	} else {
		header = fmt.Sprintf("Reminder #%d: %s", r.ID, r.Message)
	}

	mentions := r.MentionJIDs
	if r.MentionAll {
		if members, err := c.GroupMembers(ctx, r.ChatJID); err == nil && len(members) > 0 {
			mentions = members
		}
	}

	mentionTags := formatMentionTags(mentions)
	if len(mentionTags) > 0 {
		header = strings.Join(mentionTags, " ") + "\n" + header
	}

	return c.SendText(ctx, r.ChatJID, "", "", header, mentions)
}

// NotifyBirthday implements reminder.Notifier to send morning birthday shoutouts.
func (c *Client) NotifyBirthday(ctx context.Context, b group.Birthday) error {
	text := fmt.Sprintf("Happy Birthday, %s! Wishing you an amazing year ahead!", b.PersonName)
	return c.SendText(ctx, b.ChatJID, "", "", text, nil)
}

func formatMentionTags(jids []string) []string {
	tags := make([]string, 0, len(jids))
	for _, jidStr := range jids {
		if parsed, err := types.ParseJID(jidStr); err == nil && parsed.User != "" {
			tags = append(tags, "@"+parsed.User)
		}
	}
	return tags
}

func extractIncomingMessage(evt *events.Message, botJID types.JID) IncomingMessage {
	msg := evt.Message
	if msg == nil {
		return IncomingMessage{}
	}

	text := msg.GetConversation()
	var quotedText string
	var isBotMentioned bool
	var isReplyToBot bool

	if ext := msg.GetExtendedTextMessage(); ext != nil {
		if text == "" {
			text = ext.GetText()
		}
		if ctxInfo := ext.GetContextInfo(); ctxInfo != nil {
			if quoted := ctxInfo.GetQuotedMessage(); quoted != nil {
				quotedText = extractQuotedText(quoted)
			}
			for _, mentioned := range ctxInfo.GetMentionedJID() {
				if parsed, err := types.ParseJID(mentioned); err == nil && parsed.User == botJID.User && botJID.User != "" {
					isBotMentioned = true
				}
			}
			if participant := ctxInfo.GetParticipant(); participant != "" && botJID.User != "" {
				if parsed, err := types.ParseJID(participant); err == nil && parsed.User == botJID.User {
					isReplyToBot = true
				}
			}
		}
	}

	return IncomingMessage{
		ID:             string(evt.Info.ID),
		ChatJID:        evt.Info.Chat.String(),
		SenderJID:      evt.Info.Sender.ToNonAD().String(),
		SenderName:     evt.Info.PushName,
		IsGroup:        evt.Info.IsGroup,
		IsFromMe:       evt.Info.IsFromMe,
		Text:           strings.TrimSpace(text),
		QuotedText:     strings.TrimSpace(quotedText),
		IsBotMentioned: isBotMentioned,
		IsReplyToBot:   isReplyToBot,
	}
}

func extractQuotedText(quoted *waE2E.Message) string {
	if text := quoted.GetConversation(); text != "" {
		return text
	}
	if ext := quoted.GetExtendedTextMessage(); ext != nil {
		return ext.GetText()
	}
	if img := quoted.GetImageMessage(); img != nil {
		return img.GetCaption()
	}
	if vid := quoted.GetVideoMessage(); vid != nil {
		return vid.GetCaption()
	}
	return ""
}
