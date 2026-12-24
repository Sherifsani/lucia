# Lucia User Guide

Lucia is your WhatsApp group assistant for downloading videos/audio, setting reminders & alarms, summarizing missed chats, managing shared lists, splitting bills, and tracking birthdays.

You can interact with Lucia in **two ways**:
1. **Slash commands** (e.g. `/download`, `/summary`, `/help`)
2. **Natural language** — mention `@Lucia`, start with `Lucia, ...`, or reply to any of her messages (in a 1:1 DM, just message her directly).

Need quick help inside WhatsApp? Send `/help`, `/help <topic>` (e.g. `/help split`), or ask *"Lucia, how do I use you?"*.

---

## 1. Video & Audio Downloads

Supported platforms include **YouTube, TikTok, X (Twitter), Facebook, Instagram, Reddit**, and 1,000+ other sites.

### Download a video
```text
/download https://www.tiktok.com/@user/video/123456
/dl https://x.com/user/status/123456
```
Or **reply** to someone else's message that contains a link with:
```text
/download
```

### Download MP3 audio only
```text
/audio https://www.youtube.com/watch?v=dQw4w9WgXcQ
/mp3 https://www.youtube.com/watch?v=dQw4w9WgXcQ
```
Or **reply** to any link with `/audio` or `/mp3`.

**What to expect:**
- Lucia reacts with `⏳` while downloading, `✅` when done, or `❌` if it fails.
- Files up to **16 MB** are sent as playable inline videos/audio.
- Files between **16 MB and 50 MB** are sent as a WhatsApp document so they still go through cleanly.

---

## 2. Reminders & Alarms

### Set a reminder
```text
/remind check the oven in 20 minutes
Lucia, remind me to pay rent on the 1st at 9am
Lucia, remind everyone about the flight tomorrow at 6am
```
- Saying **"everyone"** or **"the group"** tags all group members when the reminder fires.
- Supports recurring schedules: **daily**, **weekly**, or **weekdays (Mon–Fri)** (e.g. *"Lucia, remind everyone every weekday at 9am to post standup"*).

### Set an urgent alarm
Alarms keep pinging the chat every 2 minutes (up to 3 times by default) until someone dismisses them:
```text
/alarm wake up for the airport tomorrow at 5:30am
```
To silence a ringing alarm immediately:
```text
/stop
```

### View or cancel reminders
```text
/reminders
Lucia, cancel reminder #3
```

---

## 3. Catch-Up Summaries (`/summary`)

Lucia keeps a rolling buffer of recent group messages so anyone who was busy can catch up in seconds:
```text
/summary
/summary what did everyone decide about Saturday?
Lucia, what did I miss?
```

---

## 4. Tag Everyone (`/everyone`)

Need everyone's attention for an announcement?
```text
/everyone Meeting starts in 10 minutes!
/all Vote on the restaurant before 6pm
```

---

## 5. Shared Group Lists (`/list`)

Keep running lists for anything—`todo`, `shopping`, `movies`, `trip`, etc.:
```text
/list add Milk and eggs to shopping
Lucia, add Interstellar to the movies list
/list
/list shopping
Lucia, mark item #4 as done
```

---

## 6. Split Bills & Balances (`/split`, `/balances`)

Track shared group expenses in any currency and automatically simplify who owes whom:
```text
/split I paid $60 for pizza split between Alice, Bob, Charlie
Lucia, Bob paid 30 USD for drinks for Alice, Bob, Charlie
/balances
Lucia, settle all expenses
```
Balances are calculated in exact cents with simplified transfers (e.g. *"Charlie owes Alice USD 30.00"*).

---

## 7. Birthday Tracker (`/birthdays`)

Save group birthdays once and Lucia automatically posts a birthday shoutout at **9:00 AM** local time every year:
```text
/birthdays add Sarah on March 14
/birthdays
Lucia, remove Sarah's birthday
```

---

## 8. Admin & Setup Commands

| Command | Purpose |
| :--- | :--- |
| `/help` | Full command overview inside WhatsApp |
| `/help <topic>` | Detailed examples (`download`, `reminders`, `split`, `list`, `summary`) |
| `/groupid` | Prints the current chat's JID for locking down `ALLOWED_GROUPS` in `.env` |
