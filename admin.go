package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// handleAdminCommand implements the authoring flow. All commands here are
// gated by the ADMIN_IDS allow-list checked in main.
//
// Typical workflow:
//
//	/new My Story          — start a draft
//	/write <text>          — append chapter 1, 2, 3, ...
//	/choice 1 3 Enter cave — on chapter 1, add a button to chapter 3
//	/draft                 — inspect the current draft
//	/publish               — make it visible in /books
func (b *Bot) handleAdminCommand(msg *tgbotapi.Message) error {
	args := strings.TrimSpace(msg.CommandArguments())

	switch msg.Command() {
	case "new":
		if args == "" {
			return b.reply(msg, "Usage: /new <title>")
		}
		id, err := b.store.CreateBook(args, msg.From.ID)
		if err != nil {
			return err
		}
		return b.reply(msg, fmt.Sprintf(
			"📝 Started draft #%d “%s”.\n\nAdd chapters in order with /write <text>.\nLink them with /choice <from> <to> <label>.\nFinish with /publish.", id, args))

	case "write":
		if args == "" {
			return b.reply(msg, "Usage: /write <chapter text>")
		}
		draft, err := b.store.CurrentDraft(msg.From.ID)
		if errors.Is(err, ErrNotFound) {
			return b.reply(msg, "You have no draft. Start one with /new <title>.")
		}
		if err != nil {
			return err
		}
		pos, err := b.store.AddChapter(draft.ID, args)
		if err != nil {
			return err
		}
		return b.reply(msg, fmt.Sprintf("✅ Chapter %d added to “%s”.", pos, draft.Title))

	case "choice":
		draft, err := b.store.CurrentDraft(msg.From.ID)
		if errors.Is(err, ErrNotFound) {
			return b.reply(msg, "You have no draft. Start one with /new <title>.")
		}
		if err != nil {
			return err
		}
		fields := strings.SplitN(args, " ", 3)
		if len(fields) < 3 {
			return b.reply(msg, "Usage: /choice <from chapter #> <to chapter #> <button label>\nExample: /choice 1 3 Enter the cave")
		}
		from, err1 := strconv.Atoi(fields[0])
		to, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil || from < 1 || to < 1 {
			return b.reply(msg, "Chapter numbers must be positive integers: /choice <from> <to> <label>")
		}
		label := strings.TrimSpace(fields[2])
		if label == "" {
			return b.reply(msg, "The button label must not be empty.")
		}
		if err := b.store.AddChoice(draft.ID, from, to, label); err != nil {
			return b.reply(msg, "⚠️ "+err.Error())
		}
		return b.reply(msg, fmt.Sprintf("🔀 On chapter %d: button “%s” → chapter %d.", from, label, to))

	case "draft":
		draft, err := b.store.CurrentDraft(msg.From.ID)
		if errors.Is(err, ErrNotFound) {
			return b.reply(msg, "You have no draft. Start one with /new <title>.")
		}
		if err != nil {
			return err
		}
		chapters, err := b.store.ChapterCount(draft.ID)
		if err != nil {
			return err
		}
		return b.reply(msg, fmt.Sprintf(
			"📝 Current draft: “%s” (#%d)\nChapters: %d\n\n/write <text> — add the next chapter\n/choice <from> <to> <label> — add a branch\n/publish — publish it",
			draft.Title, draft.ID, chapters))

	case "publish":
		draft, err := b.store.CurrentDraft(msg.From.ID)
		if errors.Is(err, ErrNotFound) {
			return b.reply(msg, "You have no draft to publish. Start one with /new <title>.")
		}
		if err != nil {
			return err
		}
		chapters, err := b.store.ChapterCount(draft.ID)
		if err != nil {
			return err
		}
		if chapters == 0 {
			return b.reply(msg, "⚠️ Add at least one chapter with /write before publishing.")
		}
		if err := b.store.PublishBook(draft.ID); err != nil {
			return err
		}
		return b.reply(msg, fmt.Sprintf("📖 “%s” is published! Readers can find it in /books.", draft.Title))
	}
	return nil
}
