package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// handleCallback routes inline-button presses from readers navigating a story.
// Callback data format:
//
//	book:<id>  — open (or resume) a book from the library
//	ch:<id>    — jump to a chapter
//	again:<id> — restart a book from its first chapter
//	lib        — back to the library
func (b *Bot) handleCallback(cb *tgbotapi.CallbackQuery) error {
	if cb.Message == nil || cb.From == nil {
		return nil
	}
	chatID := cb.Message.Chat.ID
	data := cb.Data

	switch {
	case data == "lib":
		return b.showLibrary(chatID)

	case strings.HasPrefix(data, "book:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "book:"), 10, 64)
		if err != nil {
			return b.answerCallback(cb.ID, "This button is broken.")
		}
		if err := b.openBook(cb.From.ID, chatID, id); err != nil {
			return b.answerCallback(cb.ID, err.Error())
		}
		return nil

	case strings.HasPrefix(data, "again:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "again:"), 10, 64)
		if err != nil {
			return b.answerCallback(cb.ID, "This button is broken.")
		}
		first, err := b.store.FirstChapter(id)
		if err != nil {
			return b.answerCallback(cb.ID, "This book has no chapters yet.")
		}
		return b.showChapter(cb.From.ID, chatID, first)

	case strings.HasPrefix(data, "ch:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "ch:"), 10, 64)
		if err != nil {
			return b.answerCallback(cb.ID, "This button is broken.")
		}
		ch, err := b.store.GetChapter(id)
		if err != nil {
			return b.answerCallback(cb.ID, "That chapter is no longer available.")
		}
		return b.showChapter(cb.From.ID, chatID, ch)
	}
	return b.answerCallback(cb.ID, "")
}

func (b *Bot) answerCallback(cbID, text string) error {
	_, err := b.api.Send(tgbotapi.NewCallback(cbID, text))
	return err
}

// showLibrary lists all published books as inline buttons.
func (b *Bot) showLibrary(chatID int64) error {
	books, err := b.store.PublishedBooks()
	if err != nil {
		return err
	}
	msg := tgbotapi.NewMessage(chatID, "")
	if len(books) == 0 {
		msg.Text = "📚 The library is empty right now. Check back soon!"
	} else {
		msg.Text = "📚 *Library* — choose your next story:"
		msg.ParseMode = tgbotapi.ModeMarkdown
		var rows [][]tgbotapi.InlineKeyboardButton
		for _, book := range books {
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("📖 "+book.Title, fmt.Sprintf("book:%d", book.ID)),
			))
		}
		msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	}
	_, err = b.api.Send(msg)
	return err
}

// openBook resumes a reader's saved position, or starts at chapter one.
func (b *Bot) openBook(userID, chatID, bookID int64) error {
	book, err := b.store.GetBook(bookID)
	if err != nil {
		return errors.New("that book is no longer available")
	}
	if book.Status != "published" {
		return errors.New("that book is not published yet")
	}
	ch, err := b.store.GetProgress(userID, bookID)
	if errors.Is(err, ErrNotFound) {
		if ch, err = b.store.FirstChapter(bookID); err != nil {
			return errors.New("that book has no chapters yet")
		}
	} else if err != nil {
		return err
	}
	return b.showChapter(userID, chatID, ch)
}

// showChapter sends the chapter text plus its choice buttons (or a
// next-chapter / end-of-book button for linear stories), and saves progress.
func (b *Bot) showChapter(userID, chatID int64, ch Chapter) error {
	if err := b.store.SaveProgress(userID, ch); err != nil {
		return err
	}

	choices, err := b.store.ChoicesFor(ch.ID)
	if err != nil {
		return err
	}

	var rows [][]tgbotapi.InlineKeyboardButton
	for _, c := range choices {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(c.Label, fmt.Sprintf("ch:%d", c.NextChapterID)),
		))
	}
	if len(rows) == 0 {
		if next, err := b.store.NextChapter(ch.BookID, ch.Position); err == nil {
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("➡️ Next", fmt.Sprintf("ch:%d", next.ID)),
			))
		} else {
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("🔚 Restart", fmt.Sprintf("again:%d", ch.BookID)),
				tgbotapi.NewInlineKeyboardButtonData("📚 Library", "lib"),
			))
		}
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("📚 Library", "lib"),
	))

	parts := splitText(ch.Body, 4096)
	for i, part := range parts {
		msg := tgbotapi.NewMessage(chatID, part)
		if i == len(parts)-1 {
			msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
		}
		if _, err := b.api.Send(msg); err != nil {
			return err
		}
	}
	return nil
}

// splitText cuts long chapter bodies into Telegram-sized chunks, preferring
// paragraph breaks so the story stays readable.
func splitText(s string, max int) []string {
	if len(s) <= max {
		return []string{s}
	}
	var parts []string
	for len(s) > max {
		cut := max
		if idx := strings.LastIndex(s[:max], "\n\n"); idx > max/2 {
			cut = idx
		}
		parts = append(parts, s[:cut])
		s = strings.TrimLeft(s[cut:], "\n")
	}
	if s != "" {
		parts = append(parts, s)
	}
	return parts
}
