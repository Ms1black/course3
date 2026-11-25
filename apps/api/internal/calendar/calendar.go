package calendar

import (
	"context"
	"errors"
	"time"
)

var ErrConflict = errors.New("approved plan changed")
var ErrInvalid = errors.New("invalid calendar result")

type Event struct {
	Block      string    `json:"block_id"`
	Title      string    `json:"title"`
	Start      time.Time `json:"start_at"`
	End        time.Time `json:"end_at"`
	Remove     bool      `json:"remove"`
	Identifier string    `json:"event_identifier"`
}
type Result struct {
	Block    string `json:"block_id"`
	Event    string `json:"event_identifier"`
	Calendar string `json:"calendar_identifier"`
	Status   string `json:"status"`
}
type Store interface {
	Manifest(context.Context, string, string) ([]Event, error)
	Record(context.Context, string, string, []Result) error
}
