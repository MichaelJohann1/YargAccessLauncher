package ui

import (
	"os"
	"strings"
	"testing"
)

// TestChartHelpHTML checks the help page has its headings, lists and every key, and no stray
// Markdown.
func TestChartHelpHTML(t *testing.T) {
	page := chartHelpHTML(false)
	for _, want := range []string{
		"<h1", ">Chart editor help</h1>", ">Starting a new song</h2>", "<ol>", "<strong>song</strong>",
		">Every key</h2>", "<h3", "<ul>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("help page lacks %q", want)
		}
	}
	for _, bad := range []string{"<em>", "**", "\n# ", "\n## "} {
		if strings.Contains(page, bad) {
			t.Errorf("help page has %q", bad)
		}
	}
	if dir := os.Getenv("CHART_HELP_OUT"); dir != "" {
		os.WriteFile(dir, []byte(page), 0o644)
	}
}
