package main

import (
	"path/filepath"
	"testing"
)

func TestStoryFlow(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.UpsertUser(42, "admin", true); err != nil {
		t.Fatal(err)
	}

	id, err := s.CreateBook("The Cave", 42)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"Entrance.", "Left: dragon.", "Right: treasure."} {
		if _, err := s.AddChapter(id, body); err != nil {
			t.Fatal(err)
		}
	}
	n, _ := s.ChapterCount(id)
	if n != 3 {
		t.Fatalf("chapters = %d, want 3", n)
	}
	if err := s.AddChoice(id, 1, 2, "Go left"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddChoice(id, 1, 3, "Go right"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddChoice(id, 1, 9, "Nowhere"); err == nil {
		t.Fatal("expected error for missing chapter")
	}
	if err := s.PublishBook(id); err != nil {
		t.Fatal(err)
	}

	books, err := s.PublishedBooks()
	if err != nil || len(books) != 1 {
		t.Fatalf("published books = %v, err %v", books, err)
	}

	first, err := s.FirstChapter(id)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := s.ChoicesFor(first.ID)
	if err != nil || len(choices) != 2 {
		t.Fatalf("choices = %v, err %v", choices, err)
	}
	if choices[0].Label != "Go left" {
		t.Fatalf("choice order wrong: %v", choices[0])
	}

	// reader resumes at saved chapter
	target, err := s.GetChapter(choices[1].NextChapterID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveProgress(7, target); err != nil {
		t.Fatal(err)
	}
	ch, err := s.GetProgress(7, id)
	if err != nil || ch.Position != 3 {
		t.Fatalf("progress = %+v, err %v", ch, err)
	}
	bk, ch2, err := s.LastProgress(7)
	if err != nil || bk.Title != "The Cave" || ch2.Position != 3 {
		t.Fatalf("last progress = %+v %+v, err %v", bk, ch2, err)
	}

	// drafts are isolated per author
	if _, err := s.CurrentDraft(42); err != ErrNotFound {
		t.Fatal("published book should not be returned as draft")
	}

	// long chapter splits at Telegram limit
	parts := splitText("hello", 4096)
	if len(parts) != 1 {
		t.Fatal("short text should not split")
	}
	long := ""
	for i := 0; i < 9000; i++ {
		long += "a"
	}
	parts = splitText(long, 4096)
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	if total != 9000 {
		t.Fatalf("split lost bytes: %d", total)
	}
}
