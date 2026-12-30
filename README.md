# story bot

A [Telegram](https://telegram.org/) bot for writing and publishing books, built
with [Go](https://go.dev/) and
[go-telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api).

> This repo is the skeleton stage of the bot: core commands work, and the
> book-publishing commands are stubbed out ready to be implemented.

## Commands

| Command | What it does |
| --- | --- |
| `/start` | Greets you |
| `/help` | Lists the commands |
| `/ping` | Replies `pong` — useful for checking the bot is running |
| `/new <title>` | 🚧 Start a new book draft |
| `/write <text>` | 🚧 Add text to the current draft |
| `/publish` | 🚧 Publish the current draft as a book |
| `/books` | 🚧 List your books |

## Requirements

- Go 1.23 or newer
- A bot token from [@BotFather](https://t.me/BotFather)

## Setup

```
git clone https://github.com/liltyke256/my-first-tg-bot.git
cd my-first-tg-bot

go mod tidy

cp .env.example .env    # then paste your real token into .env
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

Open Telegram, find your bot, and send it `/start`. Stop it with `Ctrl+C`.

## Keeping the token secret

`.env` is listed in `.gitignore`, so it will not be committed. If you ever paste
a token into a public file or commit it by mistake, revoke it immediately with
@BotFather (`/revoke`) — bots on public repos get scraped within minutes.

## Project layout

```
main.go        — bot entrypoint, command routing, and placeholder handlers
go.mod         — Go module and dependencies
.env.example   — template for your BOT_TOKEN
```

## Implementing the book commands

The book commands currently reply with a "not implemented yet" message. Each one
is a `case` in `handleCommand` in `main.go` — replace the `notImplemented`
replies with real logic (draft storage, chapter handling, and publishing) as
the bot grows.
