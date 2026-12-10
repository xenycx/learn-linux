package ai

import "testing"

func TestNormModel(t *testing.T) {
	for _, c := range [][2]string{
		{"anthropic/claude-sonnet-4-5-20250929", "anthropic/claude-sonnet-4.5"},
		{"openai/gpt-4o-2024-08-06", "openai/gpt-4o"},
		{"google/gemini-2.5-flash", "google/gemini-2.5-flash"},
		{"deepseek/deepseek-chat", "deepseek/deepseek-chat"},
	} {
		if a, b := normModel(c[0]), normModel(c[1]); a != b {
			t.Errorf("%q -> %q, %q -> %q", c[0], a, c[1], b)
		}
	}
	if PresetByID("anthropic").BaseURL != "https://api.anthropic.com" {
		t.Fatal("anthropic base url")
	}
}
