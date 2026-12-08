package ai

import "testing"

func TestProposalValidation(t *testing.T) {
	for _, raw := range []string{`{}`, `{"subtasks":[]}`, `{"subtasks":[{"title":" ","estimated_minutes":10}]}`, `{"subtasks":[{"title":"A","estimated_minutes":1441}]}`, `{"subtasks":[{"title":"A","estimated_minutes":4}]}`, `{"subtasks":[{"title":"A","estimated_minutes":20,"user_id":"x"}]}`, `{"subtasks":[{"title":"A","estimated_minutes":20}]} {}`} {
		if _, e := ParseProposal(raw); e == nil {
			t.Fatal(raw)
		}
	}
	p, e := ParseProposal(`{"subtasks":[{"title":"  Read  ","estimated_minutes":45}]}`)
	if e != nil || p.Subtasks[0].Title != "Read" {
		t.Fatal(p, e)
	}
}

func TestFencedSuggestionArray(t *testing.T) {
	p, e := ParseProposal("```json\n" + `[{"title":"Read","estimated_minutes":10}]` + "\n```")
	if e != nil || len(p.Subtasks) != 1 {
		t.Fatal(e)
	}
}

func TestSingleSuggestionObject(t *testing.T) {
	p, err := ParseProposal(`{"title":"Walk","estimated_minutes":20}`)
	if err != nil || len(p.Subtasks) != 1 || p.Subtasks[0].Minutes != 20 {
		t.Fatal(p, err)
	}
}
