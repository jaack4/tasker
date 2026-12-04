package store

import (
	"errors"
	"testing"
	"time"
)

func TestNotesLifecycle(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	if _, err := s.CreateNote(0, "  \n "); err == nil {
		t.Fatal("expected empty note to be rejected")
	}

	work, _ := s.CreateWorkspace("Work", "")
	inbox, err := s.CreateNote(0, "Gift ideas\n- a book\n")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if inbox.WorkspaceName != DefaultWorkspaceName || inbox.Body != "Gift ideas\n- a book" {
		t.Fatalf("unexpected note: %+v", inbox)
	}
	if inbox.Headline() != "Gift ideas" || !inbox.HasMore() {
		t.Fatalf("headline/hasMore wrong: %q %v", inbox.Headline(), inbox.HasMore())
	}

	now = now.Add(time.Minute)
	wn, _ := s.CreateNote(work.ID, "Deploy URL: https://example.test")

	all, _ := s.ListNotes(0, "")
	if len(all) != 2 || all[0].ID != wn.ID {
		t.Fatalf("expected newest first, got %+v", all)
	}
	if got, _ := s.ListNotes(work.ID, ""); len(got) != 1 || got[0].ID != wn.ID {
		t.Fatalf("workspace filter wrong: %+v", got)
	}
	if got, _ := s.ListNotes(0, "BOOK"); len(got) != 1 || got[0].ID != inbox.ID {
		t.Fatalf("search wrong: %+v", got)
	}
	if ws, _ := s.ListWorkspaces(); ws[0].NoteCount != 1 || ws[1].NoteCount != 1 {
		t.Fatalf("note counts wrong: %+v", ws)
	}

	// Editing bumps it to the top.
	now = now.Add(time.Minute)
	if _, err := s.UpdateNote(inbox.ID, "Gift ideas\n- a book\n- socks", 0); err != nil {
		t.Fatalf("update: %v", err)
	}
	if all, _ := s.ListNotes(0, ""); all[0].ID != inbox.ID {
		t.Fatalf("expected edited note first, got %+v", all)
	}

	moved, err := s.MoveNote(inbox.ID, work.ID)
	if err != nil || moved.WorkspaceID != work.ID {
		t.Fatalf("move: %v %+v", err, moved)
	}

	// Delete, restore, and purge.
	if err := s.DeleteNote(wn.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteNote(wn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
	if _, err := s.GetNote(wn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted err = %v", err)
	}
	if got, _ := s.ListNotes(0, ""); len(got) != 1 {
		t.Fatalf("expected deleted note hidden, got %+v", got)
	}
	if _, err := s.RestoreNote(wn.ID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	_ = s.DeleteNote(wn.ID)
	if err := s.purgeDeletedNotes(now.Add(DeletedTaskRetention + time.Minute)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if _, err := s.RestoreNote(wn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restore after purge err = %v", err)
	}

	// Deleting a workspace moves its notes (even deleted ones) to Inbox.
	gone, _ := s.CreateNote(work.ID, "soon deleted")
	_ = s.DeleteNote(gone.ID)
	if err := s.DeleteWorkspace(work.ID); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	n, err := s.GetNote(inbox.ID)
	if err != nil || n.WorkspaceName != DefaultWorkspaceName {
		t.Fatalf("expected note moved to Inbox: %v %+v", err, n)
	}
	if r, err := s.RestoreNote(gone.ID); err != nil || r.WorkspaceName != DefaultWorkspaceName {
		t.Fatalf("expected deleted note restorable into Inbox: %v %+v", err, r)
	}
}
