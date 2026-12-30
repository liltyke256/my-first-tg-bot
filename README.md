# story bot

An interactive-story Telegram bot built with [Go](https://go.dev/),
[go-telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api)
and **SQLite** ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite),
pure Go — no cgo). All books, chapters, branches and reader progress live in
the database file, not in RAM, so the bot stays lightweight.

## Reader commands

| Command | What it does |
| --- | --- |
| `/start` | Greets you |
| `/help` | Lists the commands |
| `/ping` | Replies `pong` |
| `/books` | Opens the 📚 library — pick a published book from inline buttons |
| `/resume` | Continues the last story you were reading |

Reading a story: each chapter is sent with inline buttons. A chapter with
**choices** shows one button per branch (interactive story); a linear chapter
shows **➡️ Next**; the final chapter shows **🔚 Restart** and **📚 Library**.
Progress is saved automatically, so `/books` → same book picks up where you
left off.

## Authoring (admin only)

Admins are the Telegram user IDs listed in `ADMIN_IDS`. Send `/whoami` to the
bot to see your ID.

| Command | What it does |
| --- | --- |
| `/new <title>` | Starts a new book draft |
| `/write <text>` | Appends the next chapter (1, 2, 3, …) to your draft |
| `/choice <from> <to> <label>` | On chapter `<from>`, adds a button labelled `<label>` leading to chapter `<to>` |
| `/draft` | Shows your current draft (title, chapter count) |
| `/publish` | Publishes the draft — it appears in everyone's `/books` |

### Example: a branching story

```
/new The Cave
/write You stand before a dark cave. A path splits left and right.
/write You go left and find a sleeping dragon.
/write You go right and find a treasure chest.
/choice 1 2 Go left
/choice 1 3 Go right
/publish
```

Chapter 1 now shows two buttons; each choice leads to its own chapter.
Chapters without choices simply continue in order.

## Requirements

- Go 1.26 or newer
- A bot token from [@BotFather](https://t.me/BotFather)

## Setup

```
git clone https://github.com/liltyke256/my-first-tg-bot.git
cd my-first-tg-bot

go mod tidy

cp .env.example .env    # then set BOT_TOKEN and ADMIN_IDS
```

## Run

```
go run .
```

Or build a binary and run it:

```
go build -o story-bot .
./story-bot
```

## Configuration (.env)

| Variable | Default | Meaning |
| --- | --- | --- |
| `BOT_TOKEN` | — | Bot token from @BotFather (required) |
| `ADMIN_IDS` | — | Comma-separated Telegram IDs allowed to author books |
| `DATABASE_PATH` | `data/story.db` | SQLite file location (WAL mode enabled) |

## Keeping the token secret

`.env` and `data/` are listed in `.gitignore`, so neither the token nor the
database will be committed. If you ever commit a token by mistake, revoke it
immediately with @BotFather (`/revoke`) — bots on public repos get scraped
within minutes.

## Project layout

```
main.go    — entrypoint, config, command routing
story.go   — reader flow: library, chapters, inline-choice callbacks
admin.go   — authoring flow: /new, /write, /choice, /draft, /publish
store.go   — SQLite schema and all database queries
store_test.go — smoke test for the story/DB flow (go test ./...)
```

### Data model

```
users          — Telegram users seen by the bot (+ is_admin flag)
books          — title, status (draft/published), author
chapters       — ordered text blocks per book
choices        — branch buttons: chapter → chapter with a label
user_progress  — each reader's current chapter per book
```

## Roadmap

- [x] SQLite storage + interactive story engine in the bot
- [ ] Telegram **Mini App**: library browser for readers
- [ ] Mini App **admin panel**: manage books/chapters/choices from a web UI
