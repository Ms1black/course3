// Package poppler runs the local PDF parser with bounded concurrency, output and runtime.
package poppler

import (
	"context"
	"course3/apps/api/internal/documents"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

type Parser struct{ slots chan struct{} }

func New() *Parser { return &Parser{make(chan struct{}, 2)} }
func (p *Parser) Extract(ctx context.Context, file io.Reader) (documents.TextResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	case <-ctx.Done():
		return documents.TextResult{}, ctx.Err()
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-nopgbrk", "-", "-")
	cmd.Stdin = file
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return documents.TextResult{}, errors.New("PDF parser unavailable")
	}
	if e = cmd.Start(); e != nil {
		return documents.TextResult{}, errors.New("PDF parser unavailable")
	}
	const limit = 1 << 20
	b, e := io.ReadAll(io.LimitReader(pipe, limit+1))
	if len(b) > limit || e != nil {
		cancel()
	}
	wait := cmd.Wait()
	if len(b) > limit {
		return documents.TextResult{Status: "failed"}, nil
	}
	if ctx.Err() != nil {
		return documents.TextResult{}, ctx.Err()
	}
	if e != nil || wait != nil || !utf8.Valid(b) {
		return documents.TextResult{Status: "failed"}, nil
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", ""))
	if text == "" {
		return documents.TextResult{Status: "unsupported"}, nil
	}
	return documents.TextResult{Status: "ready", Text: text}, nil
}
