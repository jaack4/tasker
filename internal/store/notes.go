package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jaack4/tasker/internal/model"
)

const noteSelect = `
	SELECT n.id, n.workspace_id, w.name, w.color, n.body, n.created_at, n.updated_at
	FROM notes n
	JOIN workspaces w ON w.id = n.workspace_id
`

func scanNote(scanner interface{ Scan(...any) error }) (model.Note, error) {
	var n model.Note
	var createdRaw, updatedRaw string
	if err := scanner.Scan(&n.ID, &n.WorkspaceID, &n.WorkspaceName, &n.WorkspaceColor, &n.Body, &createdRaw, &updatedRaw); err != nil {
		return n, err
	}
	n.CreatedAt = parseTS(createdRaw)
	n.UpdatedAt = parseTS(updatedRaw)
	return n, nil
}

func cleanNoteBody(body string) (string, error) {
	body = strings.TrimRight(body, " \t\r\n")
	body = strings.TrimLeft(body, "\r\n")
	if strings.TrimSpace(body) == "" {
		return "", errors.New("note cannot be empty")
	}
	return body, nil
}

// CreateNote adds a note to a workspace (0 means Inbox).
func (s *Store) CreateNote(workspaceID int64, body string) (*model.Note, error) {
	body, err := cleanNoteBody(body)
	if err != nil {
		return nil, err
	}
	if workspaceID == 0 {
		if workspaceID, err = s.InboxID(); err != nil {
			return nil, err
		}
	}
	nowStr := formatTS(s.now())
	res, err := s.db.Exec(
		`INSERT INTO notes (workspace_id, body, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		workspaceID, body, nowStr, nowStr,
	)
	if err != nil {
		return nil, fmt.Errorf("insert note: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetNote(id)
}

// GetNote returns a note that has not been deleted.
func (s *Store) GetNote(id int64) (*model.Note, error) {
	n, err := scanNote(s.db.QueryRow(noteSelect+` WHERE n.id = ? AND n.deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get note %d: %w", id, err)
	}
	return &n, nil
}

// ListNotes returns notes in a workspace (0 means all), most recently edited
// first, optionally filtered by a case-insensitive search over body and workspace.
func (s *Store) ListNotes(workspaceID int64, search string) ([]model.Note, error) {
	q := noteSelect + ` WHERE n.deleted_at IS NULL`
	var args []any
	if workspaceID != 0 {
		q += ` AND n.workspace_id = ?`
		args = append(args, workspaceID)
	}
	if search = strings.TrimSpace(search); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q += ` AND (LOWER(n.body) LIKE ? OR LOWER(w.name) LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY n.updated_at DESC, n.id DESC`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()
	var notes []model.Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, fmt.Errorf("scan note: %w", err)
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// UpdateNote replaces a note's text and workspace (0 keeps the current one).
func (s *Store) UpdateNote(id int64, body string, workspaceID int64) (*model.Note, error) {
	existing, err := s.GetNote(id)
	if err != nil {
		return nil, err
	}
	body, err = cleanNoteBody(body)
	if err != nil {
		return nil, err
	}
	if workspaceID == 0 {
		workspaceID = existing.WorkspaceID
	}
	if body == existing.Body && workspaceID == existing.WorkspaceID {
		return existing, nil
	}
	if _, err := s.db.Exec(
		`UPDATE notes SET body = ?, workspace_id = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		body, workspaceID, formatTS(s.now()), id,
	); err != nil {
		return nil, fmt.Errorf("update note %d: %w", id, err)
	}
	return s.GetNote(id)
}

// MoveNote moves a note to another workspace.
func (s *Store) MoveNote(id, workspaceID int64) (*model.Note, error) {
	n, err := s.GetNote(id)
	if err != nil {
		return nil, err
	}
	return s.UpdateNote(id, n.Body, workspaceID)
}

// DeleteNote soft-deletes a note so RestoreNote can bring it back for a while.
func (s *Store) DeleteNote(id int64) error {
	res, err := s.db.Exec(`UPDATE notes SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, formatTS(s.now()), id)
	if err != nil {
		return fmt.Errorf("delete note %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreNote undoes DeleteNote, as long as the note has not been purged yet.
func (s *Store) RestoreNote(id int64) (*model.Note, error) {
	res, err := s.db.Exec(`UPDATE notes SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return nil, fmt.Errorf("restore note %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetNote(id)
}

// purgeDeletedNotes permanently removes notes soft-deleted before cutoff.
func (s *Store) purgeDeletedNotes(cutoff time.Time) error {
	_, err := s.db.Exec(`DELETE FROM notes WHERE deleted_at IS NOT NULL AND deleted_at < ?`, formatTS(cutoff))
	return err
}
