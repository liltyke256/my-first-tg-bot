package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

var ErrNotFound = sql.ErrNoRows

type Store struct {
	db *sql.DB
}

type Book struct {
	ID        int64
	Title     string
	Status    string
	CreatedBy int64
}

type Chapter struct {
	ID       int64
	BookID   int64
	Position int
	Body     string
}

type Choice struct {
	Label         string
	NextChapterID int64
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY,
	username   TEXT NOT NULL DEFAULT '',
	is_admin   INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS books (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	title        TEXT NOT NULL,
	status       TEXT NOT NULL DEFAULT 'draft',
	created_by   INTEGER NOT NULL,
	created_at   TEXT NOT NULL DEFAULT (datetime('now')),
	published_at TEXT
);

CREATE TABLE IF NOT EXISTS chapters (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	book_id  INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	body     TEXT NOT NULL,
	UNIQUE (book_id, position)
);

CREATE TABLE IF NOT EXISTS choices (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	chapter_id      INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
	label           TEXT NOT NULL,
	next_chapter_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
	position        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS user_progress (
	user_id    INTEGER NOT NULL,
	book_id    INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	chapter_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
	updated_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (user_id, book_id)
);

CREATE INDEX IF NOT EXISTS idx_chapters_book ON chapters (book_id, position);
CREATE INDEX IF NOT EXISTS idx_choices_chapter ON choices (chapter_id);
CREATE INDEX IF NOT EXISTS idx_progress_user ON user_progress (user_id, updated_at DESC);
`

func OpenStore(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single writer connection: keeps SQLite happy and RAM usage minimal.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) UpsertUser(id int64, username string, isAdmin bool) error {
	admin := 0
	if isAdmin {
		admin = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO users (id, username, is_admin) VALUES (?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET username = excluded.username, is_admin = excluded.is_admin`,
		id, username, admin)
	return err
}

// CurrentDraft returns the admin's most recent draft book.
func (s *Store) CurrentDraft(authorID int64) (Book, error) {
	var b Book
	err := s.db.QueryRow(
		`SELECT id, title, status, created_by FROM books
		 WHERE created_by = ? AND status = 'draft' ORDER BY id DESC LIMIT 1`, authorID).
		Scan(&b.ID, &b.Title, &b.Status, &b.CreatedBy)
	return b, err
}

func (s *Store) CreateBook(title string, authorID int64) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO books (title, created_by) VALUES (?, ?)`, title, authorID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ChapterCount(bookID int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM chapters WHERE book_id = ?`, bookID).Scan(&n)
	return n, err
}

// AddChapter appends a chapter at the next free position and returns that position.
func (s *Store) AddChapter(bookID int64, body string) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var pos int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(position), 0) + 1 FROM chapters WHERE book_id = ?`, bookID).Scan(&pos); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO chapters (book_id, position, body) VALUES (?, ?, ?)`, bookID, pos, body); err != nil {
		return 0, err
	}
	return pos, tx.Commit()
}

// AddChoice links chapter at fromPos to chapter at toPos inside one book.
func (s *Store) AddChoice(bookID int64, fromPos, toPos int, label string) error {
	var fromID, toID int64
	err := s.db.QueryRow(`SELECT id FROM chapters WHERE book_id = ? AND position = ?`, bookID, fromPos).Scan(&fromID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("chapter %d does not exist", fromPos)
	}
	if err != nil {
		return err
	}
	err = s.db.QueryRow(`SELECT id FROM chapters WHERE book_id = ? AND position = ?`, bookID, toPos).Scan(&toID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("chapter %d does not exist", toPos)
	}
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO choices (chapter_id, label, next_chapter_id, position)
		 VALUES (?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM choices WHERE chapter_id = ?))`,
		fromID, label, toID, fromID)
	return err
}

func (s *Store) PublishBook(bookID int64) error {
	_, err := s.db.Exec(`UPDATE books SET status = 'published', published_at = datetime('now') WHERE id = ?`, bookID)
	return err
}

func (s *Store) PublishedBooks() ([]Book, error) {
	rows, err := s.db.Query(`SELECT id, title, status, created_by FROM books WHERE status = 'published' ORDER BY published_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var books []Book
	for rows.Next() {
		var b Book
		if err := rows.Scan(&b.ID, &b.Title, &b.Status, &b.CreatedBy); err != nil {
			return nil, err
		}
		books = append(books, b)
	}
	return books, rows.Err()
}

func (s *Store) GetBook(id int64) (Book, error) {
	var b Book
	err := s.db.QueryRow(`SELECT id, title, status, created_by FROM books WHERE id = ?`, id).
		Scan(&b.ID, &b.Title, &b.Status, &b.CreatedBy)
	return b, err
}

func (s *Store) GetChapter(id int64) (Chapter, error) {
	var c Chapter
	err := s.db.QueryRow(`SELECT id, book_id, position, body FROM chapters WHERE id = ?`, id).
		Scan(&c.ID, &c.BookID, &c.Position, &c.Body)
	return c, err
}

func (s *Store) FirstChapter(bookID int64) (Chapter, error) {
	var c Chapter
	err := s.db.QueryRow(`SELECT id, book_id, position, body FROM chapters WHERE book_id = ? ORDER BY position LIMIT 1`, bookID).
		Scan(&c.ID, &c.BookID, &c.Position, &c.Body)
	return c, err
}

func (s *Store) NextChapter(bookID int64, position int) (Chapter, error) {
	var c Chapter
	err := s.db.QueryRow(`SELECT id, book_id, position, body FROM chapters WHERE book_id = ? AND position = ?`, bookID, position+1).
		Scan(&c.ID, &c.BookID, &c.Position, &c.Body)
	return c, err
}

func (s *Store) ChoicesFor(chapterID int64) ([]Choice, error) {
	rows, err := s.db.Query(
		`SELECT label, next_chapter_id FROM choices WHERE chapter_id = ? ORDER BY position`, chapterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Choice
	for rows.Next() {
		var c Choice
		if err := rows.Scan(&c.Label, &c.NextChapterID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveProgress(userID int64, ch Chapter) error {
	_, err := s.db.Exec(
		`INSERT INTO user_progress (user_id, book_id, chapter_id, updated_at) VALUES (?, ?, ?, datetime('now'))
		 ON CONFLICT(user_id, book_id) DO UPDATE SET chapter_id = excluded.chapter_id, updated_at = datetime('now')`,
		userID, ch.BookID, ch.ID)
	return err
}

func (s *Store) GetProgress(userID, bookID int64) (Chapter, error) {
	var c Chapter
	err := s.db.QueryRow(
		`SELECT ch.id, ch.book_id, ch.position, ch.body
		 FROM user_progress p JOIN chapters ch ON ch.id = p.chapter_id
		 WHERE p.user_id = ? AND p.book_id = ?`, userID, bookID).
		Scan(&c.ID, &c.BookID, &c.Position, &c.Body)
	return c, err
}

func (s *Store) LastProgress(userID int64) (Book, Chapter, error) {
	var b Book
	var c Chapter
	err := s.db.QueryRow(
		`SELECT b.id, b.title, b.status, b.created_by, ch.id, ch.book_id, ch.position, ch.body
		 FROM user_progress p
		 JOIN books b ON b.id = p.book_id
		 JOIN chapters ch ON ch.id = p.chapter_id
		 WHERE p.user_id = ? AND b.status = 'published'
		 ORDER BY p.updated_at DESC LIMIT 1`, userID).
		Scan(&b.ID, &b.Title, &b.Status, &b.CreatedBy, &c.ID, &c.BookID, &c.Position, &c.Body)
	return b, c, err
}
