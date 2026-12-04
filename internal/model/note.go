package model

import (
	"strings"
	"time"
)

// Note is a free-form sticky note: something to keep for later that is never
// "done". It has no status or priority; it lives in a workspace until deleted.
type Note struct {
	ID             int64     `json:"id"`
	WorkspaceID    int64     `json:"workspace_id"`
	WorkspaceName  string    `json:"workspace_name"`
	WorkspaceColor string    `json:"workspace_color,omitempty"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Headline is the note's first non-blank line, used as its title in lists.
func (n Note) Headline() string {
	for _, line := range strings.Split(n.Body, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			return s
		}
	}
	return ""
}

// HasMore reports whether the note has text beyond its headline.
func (n Note) HasMore() bool {
	body := strings.TrimSpace(n.Body)
	return strings.Contains(body, "\n")
}
