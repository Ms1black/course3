package documents

import (
	"context"
	"errors"
	"io"
)

type TextResult struct{ Status, Text string }
type TextRepository interface {
	Find(context.Context, string, string) (Document, error)
	ReadText(context.Context, string, string) (TextResult, error)
	SaveText(context.Context, string, string, TextResult) error
}
type Extractor interface {
	Extract(context.Context, io.Reader) (TextResult, error)
}
type TextService struct {
	repo   TextRepository
	files  Storage
	parser Extractor
}

func NewTextService(r TextRepository, f Storage, p Extractor) *TextService {
	return &TextService{r, f, p}
}
func (s *TextService) Parse(ctx context.Context, owner, id string) (TextResult, error) {
	if !ValidID(id) {
		return TextResult{}, ErrNotFound
	}
	previous, e := s.repo.ReadText(ctx, owner, id)
	if e != nil {
		return TextResult{}, e
	}
	if previous.Status == "ready" || previous.Status == "unsupported" {
		return previous, nil
	}
	d, e := s.repo.Find(ctx, owner, id)
	if e != nil {
		return TextResult{}, e
	}
	file, e := s.files.Get(d.Key)
	if e != nil {
		return TextResult{}, errors.New("file storage unavailable")
	}
	defer file.Close()
	result, e := s.parser.Extract(ctx, file)
	if e != nil {
		return TextResult{}, e
	}
	if e = s.repo.SaveText(ctx, owner, id, result); e != nil {
		return TextResult{}, e
	}
	return result, nil
}
