package ai

import (
	"context"
	"encoding/json"
)

// Role identifies the speaker of a message in a conversation turn.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Provider is the vendor-agnostic interface every LLM backend implements.
// Adding a new provider (OpenAI, Gemini, Ollama, etc.) only requires
// implementing this single method and registering it in registry.go.
type Provider interface {
	Name() string
	Complete(ctx context.Context, req Request) (Response, error)
}

// Request is a provider-neutral chat completion request with optional tools.
type Request struct {
	SystemPrompt string
	Messages     []Message
	Tools        []ToolDefinition
	MaxTokens    int
}

// Message represents a single turn in the conversation history.
type Message struct {
	Role        Role
	Text        string
	ToolCalls   []ToolCall
	ToolResults []ToolResult
}

// ToolDefinition describes a callable tool using JSON Schema.
type ToolDefinition struct {
	Name        string
	Description string
	InputSchema map[string]any
}

// ToolCall is a request from the model to execute a named tool with JSON input.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult carries the output of a tool execution back to the model.
type ToolResult struct {
	ToolCallID string
	Content    string
	IsError    bool
}

// Response is the normalized output from any AI provider.
type Response struct {
	Text      string
	ToolCalls []ToolCall
}

// HasToolCalls reports whether the model requested one or more tool executions.
func (r Response) HasToolCalls() bool {
	return len(r.ToolCalls) > 0
}
