# my-first-tg-bot

A minimal [Telegram](https://telegram.org) bot built with
[python-telegram-bot](https://python-telegram-bot.org) (async, v22.x).

It answers four commands:

| Command | What it does |
| --- | --- |
| `/start` | Greets you |
| `/help` | Lists the commands |
| `/ping` | Replies `pong` — useful for checking the bot is running |
| `/echo <text>` | Repeats `<text>` back |

## Requirements

- Python 3.10 or newer
- A bot token from [@BotFather](https://t.me/BotFather)

## Setup

```bash
git clone https://github.com/liltyke256/my-first-tg-bot.git
cd my-first-tg-bot

python -m venv .venv
source .venv/bin/activate          # Windows: .venv\Scripts\activate

pip install -r requirements.txt

cp .env.example .env               # then paste your real token into .env
```

## Run

```bash
python bot.py
```

Open Telegram, find your bot, and send it `/start`. Stop it with `Ctrl+C`.

## Keeping the token secret

`.env` is listed in `.gitignore`, so it will not be committed. If you ever paste a
token into a public file or commit it by mistake, revoke it immediately with
@BotFather (`/revoke`) — bots on public repos get scraped within minutes.

## Adding your own command

Handlers are plain async functions registered in `main()`:

```python
from datetime import datetime  # add this at the top of bot.py


async def now(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    await update.message.reply_text(datetime.now().isoformat(timespec="seconds"))

application.add_handler(CommandHandler("now", now))
```
