package gigachat

import (
	"context"
	"course3/apps/api/internal/ai"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestConsentAtBothSends(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		c := New("fixture", "GIGACHAT_API_PERS", "GigaChat")
		calls, checks := 0, 0
		c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			body, _ := io.ReadAll(r.Body)
			response := `{"access_token":"fixture-token"}`
			if calls == 1 {
				if r.Header.Get("RqUID") == "" || string(body) != "scope=GIGACHAT_API_PERS" || r.Header.Get("Authorization") != "Basic fixture" {
					t.Fatal("incorrect OAuth request")
				}
			} else {
				if !strings.Contains(string(body), "study fixture") || r.Header.Get("Authorization") != "Bearer fixture-token" {
					t.Fatal("incorrect completion")
				}
				response = `{"choices":[{"message":{"content":"draft"}}]}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		})
		out, e := c.Generate(context.Background(), "study fixture", func() error {
			checks++
			if checks == 2 && revoke {
				return ai.ErrConsent
			}
			return nil
		})
		if revoke {
			if calls != 1 || !errors.Is(e, ai.ErrConsent) {
				t.Fatal("sent after revocation")
			}
		} else if calls != 2 || out != "draft" || e != nil {
			t.Fatal("completion failed")
		}
	}
}
