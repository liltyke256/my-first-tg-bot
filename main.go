package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const helpText = `📖 *Story Bot* — your assistant for publishing books.

*Commands*
/start — Greet the bot
/help — Show this message
/ping — Check the bot is alive

*Book commands (coming soon)*
/new <title> — Start a new book draft
/write <text> — Add text to the current draft
/publish — Publish the current draft
/books — List your books`

func main() {
	_ = godotenv.Load()

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatal("BOT_TOKEN is not set. Copy .env.example to .env and paste your token from @BotFather.")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("failed to start bot: %v", err)
	}
	log.Printf("authorized as @%s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)
	for update := range updates {
		if update.Message == nil || !update.Message.IsCommand() {
			continue
		}
		if err := handleCommand(bot, update.Message); err != nil {
			log.Printf("handler error: %v", err)
		}
	}
}

func handleCommand(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) error {
	switch msg.Command() {
	case "start":
		return reply(bot, msg, "👋 Hello! I'm Story Bot, here to help you write and publish your books.\n\nSend /help to see what I can do.")
	case "help":
		return replyMarkdown(bot, msg, helpText)
	case "ping":
		return reply(bot, msg, "pong")
	case "new":
		return reply(bot, msg, notImplemented("/new", "start a new book draft"))
	case "write":
		return reply(bot, msg, notImplemented("/write", "add text to your current draft"))
	case "publish":
		return reply(bot, msg, notImplemented("/publish", "publish your current draft as a book"))
	case "books":
		return reply(bot, msg, notImplemented("/books", "list your books"))
	default:
		return reply(bot, msg, "Unknown command. Send /help to see what I can do.")
	}
}

func notImplemented(cmd, what string) string {
	return "🚧 " + cmd + " will " + what + " — not implemented yet."
}

func reply(bot *tgbotapi.BotAPI, msg *tgbotapi.Message, text string) error {
	out := tgbotapi.NewMessage(msg.Chat.ID, text)
	out.ReplyToMessageID = msg.MessageID
	_, err := bot.Send(out)
	return err
}

func replyMarkdown(bot *tgbotapi.BotAPI, msg *tgbotapi.Message, text string) error {
	out := tgbotapi.NewMessage(msg.Chat.ID, text)
	out.ParseMode = tgbotapi.ModeMarkdown
	out.ReplyToMessageID = msg.MessageID
	_, err := bot.Send(out)
	return err
}
