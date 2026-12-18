package edit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
)

// TestMain keeps the tests off the user's own prefs and project state.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "chartedit-test")
	if err == nil {
		project.StateDir = filepath.Join(dir, "state")
	}
	code := m.Run()
	if err == nil {
		os.RemoveAll(dir)
	}
	os.Exit(code)
}
