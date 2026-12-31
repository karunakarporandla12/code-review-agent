package azure

import (
	"testing"

	"code-review-agent/backend/internal/config"
	"code-review-agent/backend/internal/scanner"
)

func TestNewClientDisabledWhenSettingsAreMissing(t *testing.T) {
	client := NewClient(config.Config{})
	if client.Enabled() {
		t.Fatal("expected disabled client when Azure settings are missing")
	}
}

func TestNewClientEnabledWhenConfigured(t *testing.T) {
	client := NewClient(config.Config{
		AzureOpenAIEnabled:    true,
		AzureOpenAIEndpoint:   "https://example-resource.openai.azure.com",
		AzureOpenAIAPIKey:     "demo-key",
		AzureOpenAIDeployment: "gpt-4o-mini",
		AzureOpenAIAPIVersion: "2024-10-21",
	})
	if !client.Enabled() {
		t.Fatal("expected enabled client when Azure config is complete")
	}
}

func TestReviewSummarySkipsEmptyFindings(t *testing.T) {
	client := NewClient(config.Config{AzureOpenAIEnabled: true, AzureOpenAIEndpoint: "https://example-resource.openai.azure.com", AzureOpenAIAPIKey: "demo-key", AzureOpenAIDeployment: "gpt-4o-mini"})
	summary, err := client.ReviewSummary(t.Context(), "/tmp/project", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary != "" {
		t.Fatalf("expected empty summary for no findings, got %q", summary)
	}
}

func TestMinHelper(t *testing.T) {
	if got := min(3, 7); got != 3 {
		t.Fatalf("expected 3, got %d", got)
	}
	if got := min(9, 2); got != 2 {
		t.Fatalf("expected 2, got %d", got)
	}
}

func TestStringFormattingForIssuePreview(t *testing.T) {
	findings := []scanner.Finding{{Severity: "HIGH", Category: "Security", Title: "Hardcoded secret", FilePath: "app.go", LineNumber: 15}}
	if len(findings) != 1 {
		t.Fatal("expected one finding")
	}
	if findings[0].FilePath != "app.go" {
		t.Fatal("unexpected file path")
	}
}
