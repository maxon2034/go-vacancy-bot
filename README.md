# go-vacancy-bot

A personal Telegram bot that watches job channels and notifies me about **junior / trainee Go developer** vacancies — and lets me answer in one tap with a ready cover letter and CV, in Russian or English.

Written in Go as a pet project.

## Features

- Monitors any number of public Telegram channels.
- Filters posts: must mention **Go/Golang** *and* a **junior / trainee / intern** level (English and Russian keywords, no false positives on words like `интернет` or `джунгли`).
- Sends the full post text to me with two buttons: **✉️ Cover letter** and **🔗 Open post**.
- The cover letter button replies with the letter text and my CV (PDF) as two separate messages, ready to forward to a recruiter. A second button switches between the Russian and English versions.
- Manage everything from the chat: `/add`, `/list`, `/remove`, `/setletter`, `/setcv`.
- Single-user: every update from anyone except `OWNER_ID` is ignored.

## How it works

```
 public channels                                   you
       │                                            ▲
       │ MTProto (gotd/td, userbot account)         │ Bot API (go-telegram/bot)
       ▼                                            │
┌──────────────┐  matching post  ┌────────────────┐ │
│   monitor    │ ──────────────▶ │      bot       │─┘
│ poll → filter│                 │ commands, UI   │
└──────┬───────┘                 └───────┬────────┘
       │            SQLite               │
       └────────▶ channels, cursors, ◀───┘
                  letters, CV file_ids
```

**Why two Telegram clients?** The Bot API cannot read channels where the bot is not an admin. So a *userbot* (a regular account over MTProto) reads the channels, and a normal bot talks to me, which gives reliable inline buttons.

**Why polling instead of live updates?** Every channel keeps a cursor (`last_msg_id`) in SQLite. Every `POLL_INTERVAL` the monitor asks for messages newer than the cursor. This survives restarts without missing posts, needs no channel membership for public channels, and is trivial to reason about. A cursor only moves past a post after the notification was delivered.

**Why file_id for the CV?** The CV PDF is uploaded to the bot once (`/setcv`), and Telegram returns a `file_id` that is stored in SQLite. No personal files or letter text live in the repository.

## Setup

### 1. Get the credentials

| Variable | Where to get it |
|---|---|
| `TG_API_ID`, `TG_API_HASH` | https://my.telegram.org → *API development tools* |
| `TG_PHONE` | phone number of the userbot account, e.g. `+375...` |
| `BOT_TOKEN` | [@BotFather](https://t.me/BotFather) → `/newbot` |
| `OWNER_ID` | your numeric Telegram ID, e.g. via [@userinfobot](https://t.me/userinfobot) |

```bash
cp .env.example .env   # and fill it in
```

### 2. Log the userbot in (once)

```bash
make login            # local
make docker-login     # Docker
```

Enter the code Telegram sends you (and the 2FA password if you have one). The session is stored in `data/session.json`.

If the code never arrives, sign in with a QR code instead (no code needed): run `make login-qr` and scan it in the Telegram app under *Settings → Devices → Link Desktop Device*.

> ⚠️ `session.json` gives full access to the account. It is git-ignored; never commit or share it. Consider using a dedicated account.

### 3. Run

```bash
make run              # local
make docker-up        # Docker (compose)
```

### 4. Configure through the chat

Open your bot and send:

```
/add @channel1 @channel2 https://t.me/channel3
/setletter ru
<letter text starts on the second line>
/setletter en
<English letter text>
```

Then send a PDF with the caption `/setcv ru`, and another with `/setcv en`.

New channels start from their latest post: only vacancies published *after* `/add` are reported.

## Commands

| Command | Description |
|---|---|
| `/add @channel ...` | Start monitoring one or more public channels |
| `/list` | Show monitored channels |
| `/remove @channel` | Stop monitoring a channel |
| `/setletter ru\|en` | Save the cover letter text |
| `/setcv ru\|en` | Attach a PDF with this caption to save the CV |

## Configuration

| Variable | Default | Description |
|---|---|---|
| `DATA_DIR` | `data` | Where `bot.db` and `session.json` live |
| `POLL_INTERVAL` | `2m` | How often channels are polled (min `30s`) |

## Development

```bash
make test    # go test -race ./...
make lint    # golangci-lint
```

```
cmd/bot/            entry point (run / login)
internal/config/    env configuration
internal/domain/    shared types
internal/filter/    vacancy matching rules (+ table tests)
internal/monitor/   MTProto userbot: polling, channel resolving, login
internal/bot/       Bot API: commands, notifications, letter buttons
internal/storage/   SQLite (modernc.org/sqlite, no CGO)
```

## Limitations

- Only **public** channels (`@username`); invite-link channels are not supported.
- Posts are delivered as text copies with a link to the original; media is not attached.
- Filtering is keyword-based, tuned for recall — expect an occasional false positive.
