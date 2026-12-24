package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestClaudeProvider_Complete_ParsesTextAndToolUse(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/messages" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if r.Header.Get("x-api-key") != "test-key" {
				t.Fatalf("missing or wrong x-api-key header")
			}
			if r.Header.Get("anthropic-version") == "" {
				t.Fatalf("missing anthropic-version header")
			}

			body, _ := json.Marshal(map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": "Scheduling that now."},
					{
						"type":  "tool_use",
						"id":    "toolu_123",
						"name":  "create_reminder",
						"input": map[string]any{"message": "Standup", "trigger_at": "2026-12-25T09:00:00Z"},
					},
				},
			})

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(string(body))),
			}, nil
		}),
	}

	provider, err := NewClaudeProvider(ClaudeOptions{
		APIKey:     "test-key",
		Model:      "claude-haiku-5-5",
		BaseURL:    "https://api.anthropic.test",
		HTTPClient: mockClient,
	})
	if err != nil {
		t.Fatalf("NewClaudeProvider() error = %v", err)
	}

	resp, err := provider.Complete(context.Background(), Request{
		SystemPrompt: "Be helpful.",
		Messages:     []Message{{Role: RoleUser, Text: "Remind me about standup"}},
	})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	if resp.Text != "Scheduling that now." {
		t.Errorf("got text %q, want %q", resp.Text, "Scheduling that now.")
	}
	if !resp.HasToolCalls() || len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].ID != "toolu_123" || resp.ToolCalls[0].Name != "create_reminder" {
		t.Errorf("unexpected tool call: %+v", resp.ToolCalls[0])
	}
}

func TestClaudeProvider_Complete_ReturnsErrorOnHTTPFailure(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":"unauthorized"}`)),
			}, nil
		}),
	}

	provider, err := NewClaudeProvider(ClaudeOptions{
		APIKey:     "bad-key",
		Model:      "claude-haiku-5-5",
		BaseURL:    "https://api.anthropic.test",
		HTTPClient: mockClient,
	})
	if err != nil {
		t.Fatalf("NewClaudeProvider() error = %v", err)
	}

	_, err = provider.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Text: "hi"}},
	})
	if err == nil {
		t.Fatal("expected error for 401 response, got nil")
	}
}
