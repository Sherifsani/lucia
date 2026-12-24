# Lucia — WhatsApp Group Assistant (Go)

A clean, lightweight WhatsApp group bot written in Go using [`whatsmeow`](https://github.com/tulir/whatsmeow).

> **Looking for chat commands & examples?** Open [docs/index.html](docs/index.html) for the interactive web documentation, read [docs/USER_GUIDE.md](docs/USER_GUIDE.md), or send `/help` inside WhatsApp.

## Features

- **Video & Audio Downloader (`/download`, `/audio`, `/mp3`)** — Downloads videos (H.264/AAC MP4) or extracts MP3 audio from YouTube, TikTok, X (Twitter), Facebook, Instagram, and 1,000+ sites via `yt-dlp` + `ffmpeg`. Supports passing a URL directly or replying to a message containing a link.
- **Reminders & Alarms (AI-powered)** — Natural language scheduling powered by a provider-agnostic AI layer (starting with **Claude Haiku**). Supports one-shot reminders, recurring reminders (`daily`, `weekly`, `weekdays`), group-wide `@everyone` reminders, and urgent alarms that nudge repeatedly until `/stop`.
- **Group Productivity Suite** — Rolling chat catch-up summaries (`/summary`), tag-all announcements (`/everyone`), shared group lists (`todo`, `shopping`, `movies`, etc.), split-bill expense tracking with automatic debt simplification (`/split`, `/balances`), and automatic morning birthday shoutouts (`/birthdays`).
- **VPS-Ready** — Pure-Go SQLite (`modernc.org/sqlite`, no CGO), single static binary, multi-stage Docker build with `yt-dlp` and `ffmpeg`.

---

## Architecture

```mermaid
flowchart LR
    WA["WhatsApp Group\n(whatsmeow)"] --> Router["Message Router\ninternal/bot/router.go"]
    Router -->|"/download, /audio"| DL["Media Downloader\nyt-dlp + ffmpeg"]
    Router -->|"/everyone, /stop"| Direct["Instant Actions\nTag-all / Stop alarm"]
    Router -->|"/remind, /summary, @Lucia"| Agent["Tool-Calling Agent\ninternal/agent"]
    Agent --> AI["ai.Provider\nClaude Haiku / OpenAI / Gemini"]
    Agent --> DB[("SQLite\nreminders.db · group.db")]
    Sched["Background Scheduler\nAlarms · Birthdays · Repeats"] -.-> DB
    Sched -.->|"scheduled delivery"| WA
```

## Project Structure

```text
cmd/lucia/main.go               Composition root & graceful shutdown
internal/
├── config/config.go            Typed environment configuration
├── ai/
│   ├── provider.go             Vendor-neutral Provider interface
│   ├── registry.go             Factory to switch providers via AI_PROVIDER
│   └── claude.go               Anthropic Claude Messages API client (tool use)
├── downloader/downloader.go    Safe yt-dlp wrapper (SSRF checks, H.264/AAC, MP3, size caps)
├── group/
│   ├── store.go                SQLite store for chat buffer, shared lists, expenses, birthdays
│   └── balance.go              Pure-Go net balance & debt simplification math
├── reminder/
│   ├── model.go                Reminder/Alarm domain types & recurrence math
│   ├── store.go                SQLite persistence (WAL mode)
│   └── scheduler.go            Background polling loop (reminders, alarm nudges, birthdays)
├── agent/
│   ├── agent.go                Tool-calling agent loop
│   ├── tools.go                Reminder & alarm tools
│   └── group_tools.go          Summary, shared lists, split expenses, and birthday tools
└── bot/
    ├── bot.go                  whatsmeow client, QR login, media upload, Notifier
    └── router.go               Command routing & allowlist enforcement
```

---

## Commands in WhatsApp

| Command / Trigger | What it does |
| :--- | :--- |
| `/download <url>` (or `/dl <url>`) | Downloads the video and sends it back (inline MP4 up to 16MB, or as a document up to 50MB). |
| `/audio <url>` (or `/mp3 <url>`) | Extracts the audio as an MP3 and sends it as a playable audio track (or document if >16MB). |
| Reply to any link with `/download` or `/audio` | Downloads video or MP3 audio from the quoted message's link. |
| `/summary` | Summarizes recent group messages into concise bullet points. |
| `/everyone <message>` | Tags every member in the group with an announcement. |
| `/remind <what & when>` | Natural language reminder (say *"remind everyone..."* to tag the whole group). |
| `/alarm <what & when>` | Urgent alarm that pings repeatedly until dismissed. |
| `/reminders` | Lists active reminders and alarms in the chat. |
| `/list` | Manage shared group lists (e.g., *"add milk to shopping list"*, *"show movies list"*). |
| `/split` & `/balances` | Record shared expenses and calculate simplified who-owes-whom balances. |
| `/birthdays` | Track group birthdays for automatic 9:00 AM shoutouts. |
| `/stop` | Immediately dismisses any currently ringing alarm. |
| `/groupid` | Prints the current chat's JID so you can lock down `ALLOWED_GROUPS`. |
| `@Lucia ...` or reply to Lucia | Chat with the AI assistant in natural language. |

---

## Switching or Adding an AI Provider

The AI layer is decoupled behind `ai.Provider` in `internal/ai/provider.go`:

1. Create a new file (e.g., `internal/ai/openai.go` or `internal/ai/gemini.go`) implementing `Name() string` and `Complete(ctx, ai.Request) (ai.Response, error)`.
2. Register the new provider in `internal/ai/registry.go`.
3. Set `AI_PROVIDER=openai` (or `gemini`) and `AI_API_KEY=...` in `.env`.

---

## Running Locally

Prerequisites: Go 1.24+, `yt-dlp`, and `ffmpeg`.

```bash
cp .env.example .env
# Edit .env and add your ANTHROPIC_API_KEY and TIMEZONE

set -a && source .env && set +a
go run ./cmd/lucia
```

On first run, scan the QR code printed in your terminal using **WhatsApp -> Linked Devices -> Link a Device** (recommended: use a dedicated secondary phone number for the bot).

---

## Deploying to a VPS (Docker)

1. Copy the repository to your VPS and configure `.env`:
   ```bash
   cp .env.example .env
   nano .env
   ```
2. Start the container:
   ```bash
   docker compose up -d --build
   ```
3. View logs to scan the WhatsApp QR code on first boot:
   ```bash
   docker compose logs -f
   ```
4. Lock down the bot to your group(s):
   - Send `/groupid` in your WhatsApp group.
   - Add the printed JID (e.g. `1203630xxxx@g.us`) to `ALLOWED_GROUPS` in `.env`.
   - Restart with `docker compose up -d`.

### VPS Tip: YouTube / Instagram IP Blocks
Cloud VPS IPs are sometimes rate-limited by YouTube or Instagram. If `yt-dlp` reports a bot check:
1. Export cookies from a logged-in browser (`cookies.txt`).
2. Save it to `./data/cookies.txt` on the VPS.
3. Set `YTDLP_COOKIES_PATH=/app/data/cookies.txt` in `.env` and restart.
4. Periodically rebuild (`docker compose build --no-cache && docker compose up -d`) to keep `yt-dlp` up to date.
