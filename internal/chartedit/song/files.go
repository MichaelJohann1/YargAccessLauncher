package song

import (
	"errors"
	"os"
	"path/filepath"
)

// LoadFolder reads a song folder's notes.mid and song.ini.
func LoadFolder(dir string) (*Song, error) {
	iniData, _ := os.ReadFile(filepath.Join(dir, "song.ini"))
	ini := ReadIni(iniData)
	mid, err := os.ReadFile(filepath.Join(dir, "notes.mid"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s := New()
			s.Ini = ini
			return s, nil
		}
		return nil, err
	}
	return ReadMidi(mid, ini)
}

// SaveFolder writes notes.mid and song.ini into a song folder. Each file is written to a temporary
// name first and then moved over the old one, so a failed save never leaves half a file.
func (s *Song) SaveFolder(dir string) error {
	if err := writeReplace(filepath.Join(dir, "notes.mid"), s.MIDI()); err != nil {
		return err
	}
	return writeReplace(filepath.Join(dir, "song.ini"), s.Ini.Bytes())
}

func writeReplace(path string, data []byte) error {
	tmp := path + ".saving"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
