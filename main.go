package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
)

const helpText = `📖 *Story Bot* — interactive stories on Telegram.

*Reader*
/start — Greet the bot
/help — Show this message
/ping — Check the bot is alive
/books — Browse the library and pick a story
/resume — Continue where you left off

*Authoring (admin only)*
/new <title> — Start a new book draft
/write <text> — Append the next chapter to your draft
/choice <from> <to> <label> — Add a branching button
/draft — Inspect your current draft
/publish — Publish the draft to the library
/whoami — Show your Telegram ID (for ADMIN_IDS)`

type Bot struct {
	api    *tgbotapi.BotAPI
	store  *Store
	admins map[int64]bool
}

func main() {
	_ = godotenv.Load()

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatal("BOT_TOKEN is not set. Copy .env.example to .env and paste your token from @BotFather.")
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "data/story.db"
	}

	store, err := OpenStore(dbPath)
	if err != nil {
		log.Fatalf("failed to open database at %s: %v", dbPath, err)
	}
	defer store.Close()

	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("failed to start bot: %v", err)
	}

	bot := &Bot{api: api, store: store, admins: parseAdminIDs(os.Getenv("ADMIN_IDS"))}
	log.Printf("authorized as @%s (db: %s, admins: %d)", api.Self.UserName, dbPath, len(bot.admins))

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	for update := range api.GetUpdatesChan(u) {
		var err error
		switch {
		case update.Message != nil:
			err = bot.handleMessage(update.Message)
		case update.CallbackQuery != nil:
			err = bot.handleCallback(update.CallbackQuery)
		}
		if err != nil {
			log.Printf("handler error: %v", err)
		}
	}
}

// parseAdminIDs reads a comma-separated list of Telegram user IDs.
func parseAdminIDs(s string) map[int64]bool {
	admins := make(map[int64]bool)
	for _, part := range strings.Split(s, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id != 0 {
			admins[id] = true
		}
	}
	return admins
}

func (b *Bot) handleMessage(msg *tgbotapi.Message) error {
	if msg.From == nil || !msg.IsCommand() {
		return nil
	}
	isAdmin := b.admins[msg.From.ID]
	if err := b.store.UpsertUser(msg.From.ID, msg.From.UserName, isAdmin); err != nil {
		log.Printf("upsert user %d: %v", msg.From.ID, err)
	}

	switch msg.Command() {
	case "start":
		return b.reply(msg, "👋 Hello! I'm Story Bot — I run interactive stories right here in Telegram.\n\nOpen /books to pick a story, or /resume to continue where you left off.")
	case "help":
		return b.replyMarkdown(msg, helpText)
	case "ping":
		return b.reply(msg, "pong")
	case "whoami":
		status := "regular user"
		if isAdmin {
			status = "admin ✅"
		}
		return b.reply(msg, fmt.Sprintf("Your Telegram ID: %d (%s)\n\nAdmins are listed in ADMIN_IDS in the bot's .env file.", msg.From.ID, status))
	case "books":
		return b.showLibrary(msg.Chat.ID)
	case "resume":
		return b.resume(msg)
	case "new", "write", "choice", "draft", "publish":
		if !isAdmin {
			return b.reply(msg, "🔒 That command is for the bot admin only.")
		}
		return b.handleAdminCommand(msg)
	default:
		return b.reply(msg, "Unknown command. Send /help to see what I can do.")
	}
}

// resume continues the most recently read published book.
func (b *Bot) resume(msg *tgbotapi.Message) error {
	book, ch, err := b.store.LastProgress(msg.From.ID)
	if errors.Is(err, ErrNotFound) {
		return b.reply(msg, "You haven't started any story yet. Browse /books to pick one!")
	}
	if err != nil {
		return err
	}
	if err := b.reply(msg, fmt.Sprintf("▶️ Continuing “%s” from chapter %d…", book.Title, ch.Position)); err != nil {
		return err
	}
	return b.showChapter(msg.From.ID, msg.Chat.ID, ch)
}

func (b *Bot) reply(msg *tgbotapi.Message, text string) error {
	out := tgbotapi.NewMessage(msg.Chat.ID, text)
	out.ReplyToMessageID = msg.MessageID
	_, err := b.api.Send(out)
	return err
}

func (b *Bot) replyMarkdown(msg *tgbotapi.Message, text string) error {
	out := tgbotapi.NewMessage(msg.Chat.ID, text)
	out.ParseMode = tgbotapi.ModeMarkdown
	out.ReplyToMessageID = msg.MessageID
	_, err := b.api.Send(out)
	return err
}
