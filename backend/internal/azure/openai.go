package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"code-review-agent/backend/internal/config"
	"code-review-agent/backend/internal/scanner"
)

type Client struct {
	endpoint   string
	apiKey     string
	deployment string
	apiVersion string
	enabled    bool
}

type requestPayload struct {
	Messages    []message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responsePayload struct {
	Choices []choice `json:"choices"`
}

type choice struct {
	Message messageContent `json:"message"`
}

type messageContent struct {
	Content string `json:"content"`
}

func NewClient(cfg config.Config) *Client {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.AzureOpenAIEndpoint), "/")
	apiKey := strings.TrimSpace(cfg.AzureOpenAIAPIKey)
	deployment := strings.TrimSpace(cfg.AzureOpenAIDeployment)
	if !cfg.AzureOpenAIEnabled || endpoint == "" || apiKey == "" || deployment == "" {
		return &Client{enabled: false}
	}
	return &Client{
		endpoint:   endpoint,
		apiKey:     apiKey,
		deployment: deployment,
		apiVersion: strings.TrimSpace(cfg.AzureOpenAIAPIVersion),
		enabled:    true,
	}
}

func (c *Client) Enabled() bool {
	return c.enabled
}

func (c *Client) ReviewSummary(ctx context.Context, root string, findings []scanner.Finding) (string, error) {
	if !c.enabled || len(findings) == 0 {
		return "", nil
	}

	topFindings := make([]string, 0, min(len(findings), 12))
	for _, finding := range findings {
		if len(topFindings) >= 12 {
			break
		}
		line := fmt.Sprintf("- %s [%s] %s (%s:%d)", finding.Severity, finding.Category, finding.Title, finding.FilePath, finding.LineNumber)
		topFindings = append(topFindings, line)
	}

	prompt := fmt.Sprintf("You are a senior security and code-quality reviewer. Review the results from the repository at %q. Summarize the main risks in a concise developer-friendly format with 3 sections: Priority risks, what to fix first, and final verdict. Use only the facts in the findings below.\n\nFindings:\n%s", root, strings.Join(topFindings, "\n"))

	payload := requestPayload{
		Messages: []message{
			{Role: "system", Content: "You are a precise secure code reviewer. Keep the response concise, actionable, and factual."},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.2,
		MaxTokens:   400,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/openai/deployments/%s/chat/completions?api-version=%s", c.endpoint, c.deployment, c.apiVersion)
	if c.apiVersion == "" {
		url = fmt.Sprintf("%s/openai/deployments/%s/chat/completions?api-version=2024-10-21", c.endpoint, c.deployment)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-key", c.apiKey)

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("azure openai request failed with status %s", resp.Status)
	}

	var result responsePayload
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", nil
	}

	summary := strings.TrimSpace(result.Choices[0].Message.Content)
	summary = strings.Trim(summary, "`\n\r ")
	if strings.HasPrefix(strings.ToLower(summary), "json") {
		summary = strings.TrimSpace(summary[4:])
	}
	return summary, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
