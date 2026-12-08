package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

var ErrConflict = errors.New("analysis revision conflict")

type Suggestion struct {
	OriginalIndex *int   `json:"original_index,omitempty"`
	Title         string `json:"title"`
	Minutes       int    `json:"estimated_minutes"`
}
type Proposal struct {
	Difficulty string       `json:"difficulty,omitempty"`
	Subtasks   []Suggestion `json:"subtasks"`
}

func ParseProposal(raw string) (Proposal, error) {
	raw = strings.TrimSpace(raw)
	if header, body, ok := strings.Cut(raw, "\n"); ok && (strings.TrimSpace(header) == "```json" || strings.TrimSpace(header) == "```") && strings.HasSuffix(body, "```") {
		raw = strings.TrimSpace(strings.TrimSuffix(body, "```"))
	}
	if strings.HasPrefix(raw, "[") {
		raw = `{"subtasks":` + raw + "}"
	}
	if strings.HasPrefix(raw, "{") {
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &fields) == nil && fields["title"] != nil {
			raw = `{"subtasks":[` + raw + `]}`
		}
	}
	var p Proposal
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if !utf8.ValidString(raw) || dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF || len(p.Subtasks) < 1 || len(p.Subtasks) > 50 {
		return Proposal{}, ErrInvalid
	}
	switch p.Difficulty {
	case "", "low", "medium", "high":
	default:
		return Proposal{}, ErrInvalid
	}
	for i := range p.Subtasks {
		s := &p.Subtasks[i]
		s.Title = strings.TrimSpace(s.Title)
		if s.Title == "" || strings.ContainsRune(s.Title, 0) || utf8.RuneCountInString(s.Title) > 500 || s.Minutes < 5 || s.Minutes > 1440 {
			return Proposal{}, ErrInvalid
		}
	}
	return p, nil
}

type Review struct {
	ID, Task, Status, Raw string
	Version, TaskVersion  int64
}
type Reviews interface {
	Latest(context.Context, string, string) (Review, error)
	Read(context.Context, string, string) (Review, error)
	Edit(context.Context, string, string, int64, Proposal) (Review, error)
	Approve(context.Context, string, string, int64, int64) (Review, error)
}
