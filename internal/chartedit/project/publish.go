package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// publishedPath is the list of copies Publish made: each project file and the copy of it.
func publishedPath() string { return filepath.Join(filepath.Dir(StateDir), "published.json") }

func readPublished() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(publishedPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func writePublished(m map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(publishedPath()), 0o755)
	return os.WriteFile(publishedPath(), b, 0o644)
}

func key(p string) string { return strings.ToLower(filepath.Clean(p)) }

// ErrNameTaken is Publish finding another chart already where the copy would go.
var ErrNameTaken = errors.New("name taken")

// Publish copies a saved project into dir (the Chorus song folder), under the project's file name.
// Saving again replaces the copy made before, so YARG never sees the song twice; a project renamed
// since has its old copy removed. A file of the same name that Publish didn't make is only replaced
// when replace is set; otherwise that is ErrNameTaken. Once replaced, the copy counts as this
// project's, so later saves replace it without asking. The copy has the project's audio edits put in
// (decode reads the stems for a count-in, at rate). It returns the copy's path and whether it is new.
func Publish(file, dir string, replace bool, decode StemDecoder, rate int) (string, bool, error) {
	target := filepath.Join(dir, filepath.Base(file))
	m := readPublished()
	ours := false
	for _, t := range m {
		if key(t) == key(target) {
			ours = true
		}
	}
	_, statErr := os.Stat(target)
	exists := statErr == nil
	if exists && !ours && !replace {
		return target, false, fmt.Errorf("%w: %s", ErrNameTaken, target)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false, err
	}
	files, meta, err := rendered(file, decode, rate)
	if err != nil {
		return "", false, err
	}
	if files != nil {
		if err := sng.Write(target, meta, files); err != nil {
			return "", false, err
		}
	} else if err := copyFile(file, target); err != nil {
		return "", false, err
	}
	if old, ok := m[key(file)]; ok && key(old) != key(target) {
		os.Remove(old)
	}
	for f, t := range m { // another project that had this name before
		if key(t) == key(target) && f != key(file) {
			delete(m, f)
		}
	}
	m[key(file)] = target
	return target, !exists, writePublished(m)
}

// movePublished keeps a renamed project's copy on record, so its next Publish replaces it.
func movePublished(from, to string) {
	m := readPublished()
	if t, ok := m[key(from)]; ok {
		delete(m, key(from))
		m[key(to)] = t
		writePublished(m)
	}
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}
