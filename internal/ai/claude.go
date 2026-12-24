package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultAnthropicBaseURL = "https://api.anthropic.com"
	anthropicAPIVersion     = "2023-06-01"
	defaultHTTPTimeout      = 60 * time.Second
	defaultClaudeMaxTokens  = 1024
)

// ClaudeOptions configures the Anthropic Claude Messages API client.
type ClaudeOptions struct {
	APIKey     string
	Model      string
	BaseURL    string
	MaxTokens  int
	HTTPClient *http.Client
}

// ClaudeProvider implements Provider using Anthropic's Messages API.
type ClaudeProvider struct {
	apiKey     string
	model      string
	baseURL    string
	maxTokens  int
	httpClient *http.Client
}

// NewClaudeProvider validates options and returns a ready-to-use Claude client.
func NewClaudeProvider(opts ClaudeOptions) (*ClaudeProvider, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, errors.New("claude provider requires an API key")
	}
	if strings.TrimSpace(opts.Model) == "" {
		return nil, errors.New("claude provider requires a model name")
	}

	baseURL := strings.TrimRight(opts.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultAnthropicBaseURL
	}

	maxTokens := opts.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultClaudeMaxTokens
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	return &ClaudeProvider{
		apiKey:     opts.APIKey,
		model:      opts.Model,
		baseURL:    baseURL,
		maxTokens:  maxTokens,
		httpClient: httpClient,
	}, nil
}

// Name returns the provider identifier.
func (c *ClaudeProvider) Name() string {
	return "claude"
}

// Complete sends a chat/tool-calling request to Anthropic's /v1/messages endpoint.
func (c *ClaudeProvider) Complete(ctx context.Context, req Request) (Response, error) {
	payload := c.buildPayload(req)
	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, fmt.Errorf("marshal claude request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create claude http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("call claude api: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("read claude response: %w", err)
	}

	if httpResp.StatusCode >= http.StatusBadRequest {
		return Response{}, fmt.Errorf("claude api error (status %d): %s", httpResp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	return parseClaudeResponse(respBody)
}

type claudeRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	System    string          `json:"system,omitempty"`
	Messages  []claudeMessage `json:"messages"`
	Tools     []claudeTool    `json:"tools,omitempty"`
}

type claudeMessage struct {
	Role    string               `json:"role"`
	Content []claudeContentBlock `json:"content"`
}

type claudeTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type claudeContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

type claudeResponse struct {
	Content []claudeContentBlock `json:"content"`
}

func (c *ClaudeProvider) buildPayload(req Request) claudeRequest {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = c.maxTokens
	}

	messages := make([]claudeMessage, 0, len(req.Messages))
	for _, msg := range req.Messages {
		messages = append(messages, toClaudeMessage(msg))
	}

	tools := make([]claudeTool, 0, len(req.Tools))
	for _, tool := range req.Tools {
		tools = append(tools, claudeTool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		})
	}

	return claudeRequest{
		Model:     c.model,
		MaxTokens: maxTokens,
		System:    req.SystemPrompt,
		Messages:  messages,
		Tools:     tools,
	}
}

func toClaudeMessage(msg Message) claudeMessage {
	blocks := make([]claudeContentBlock, 0, 1+len(msg.ToolCalls)+len(msg.ToolResults))

	if msg.Text != "" {
		blocks = append(blocks, claudeContentBlock{
			Type: "text",
			Text: msg.Text,
		})
	}
	for _, call := range msg.ToolCalls {
		blocks = append(blocks, claudeContentBlock{
			Type:  "tool_use",
			ID:    call.ID,
			Name:  call.Name,
			Input: call.Input,
		})
	}
	for _, result := range msg.ToolResults {
		blocks = append(blocks, claudeContentBlock{
			Type:      "tool_result",
			ToolUseID: result.ToolCallID,
			Content:   result.Content,
			IsError:   result.IsError,
		})
	}

	return claudeMessage{
		Role:    string(msg.Role),
		Content: blocks,
	}
}

func parseClaudeResponse(raw []byte) (Response, error) {
	var parsed claudeResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, fmt.Errorf("decode claude response: %w", err)
	}

	var textParts []string
	var toolCalls []ToolCall

	for _, block := range parsed.Content {
		switch block.Type {
		case "text":
			if block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		case "tool_use":
			toolCalls = append(toolCalls, ToolCall{
				ID:    block.ID,
				Name:  block.Name,
				Input: block.Input,
			})
		}
	}

	return Response{
		Text:      strings.TrimSpace(strings.Join(textParts, "\n")),
		ToolCalls: toolCalls,
	}, nil
}
