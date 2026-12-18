// Package library finds the charts the game has (folder songs and .sng packages) and opens one for
// the chart editor: its chart as an editable song, and its audio.
package library

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// AudioExt is the audio files a song can have; SkipStems are ones the editor doesn't play.
var (
	AudioExt  = map[string]bool{".opus": true, ".ogg": true, ".mp3": true, ".wav": true, ".flac": true}
	SkipStems = map[string]bool{"preview": true, "crowd": true}
)

// Entry is one chart in the list.
type Entry struct {
	Path                  string // the song folder, or the .sng file
	Sng                   bool
	Name, Artist, Charter string
	Parts                 []string
}

// PartsText is the parts as a list for speech.
func (e Entry) PartsText() string {
	if len(e.Parts) == 0 {
		return "no parts listed"
	}
	return strings.Join(e.Parts, ", ")
}

// partKeys is song.ini's difficulty keys and the part names they mean, in list order.
var partKeys = []struct{ key, name string }{
	{"diff_guitar", "guitar"}, {"diff_bass", "bass"}, {"diff_rhythm", "rhythm"}, {"diff_guitar_coop", "co-op guitar"},
	{"diff_keys", "keys"}, {"diff_drums", "drums"}, {"diff_keys_real", "pro keys"}, {"diff_vocals", "vocals"},
	{"diff_vocals_harm", "harmonies"},
}

func entryFromIni(path string, isSng bool, meta map[string]string) Entry {
	e := Entry{Path: path, Sng: isSng, Name: meta["name"], Artist: meta["artist"], Charter: meta["charter"]}
	if e.Charter == "" {
		e.Charter = meta["frets"]
	}
	if e.Name == "" {
		e.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	for _, p := range partKeys {
		if v, err := strconv.Atoi(strings.TrimSpace(meta[p.key])); err == nil && v >= 0 {
			e.Parts = append(e.Parts, p.name)
		}
	}
	return e
}

// iniMap reads a song.ini as lower-case keys.
func iniMap(path string) map[string]string {
	data, _ := os.ReadFile(path)
	return song.ReadIni(data).Map()
}

// Scan lists every chart under the folders (recursively), sorted by name then artist. A folder is a
// song when it has notes.mid or notes.chart. The official setlist (.yargsong) isn't listed.
func Scan(folders []string) []Entry {
	var out []Entry
	seen := map[string]bool{}
	for _, root := range folders {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			key := strings.ToLower(filepath.Clean(p))
			if seen[key] {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			seen[key] = true
			if d.IsDir() {
				if chartFile(p) != "" {
					out = append(out, entryFromIni(p, false, iniMap(filepath.Join(p, "song.ini"))))
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(p), ".sng") {
				if meta, err := sng.ReadMetadata(p); err == nil {
					out = append(out, entryFromIni(p, true, meta))
				}
			}
			return nil
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return strings.ToLower(out[i].Artist) < strings.ToLower(out[j].Artist)
	})
	return out
}

// chartFile is the folder's notes.mid, else notes.chart (any case), or "".
func chartFile(dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	chart := ""
	for _, e := range ents {
		switch strings.ToLower(e.Name()) {
		case "notes.mid":
			return filepath.Join(dir, e.Name())
		case "notes.chart":
			chart = filepath.Join(dir, e.Name())
		}
	}
	return chart
}

// Loaded is an opened chart.
type Loaded struct {
	Song *song.Song
	// Audio is each audio file's bytes, with its lower-case name.
	Audio      [][]byte
	AudioNames []string
	// FromChart says the song was read from a notes.chart.
	FromChart bool
	// Edits is a project's audio edits; deleted stems are already left out of Audio.
	Edits Edits
}

// Open reads a chart and its audio.
func Open(e Entry) (*Loaded, error) {
	if e.Sng {
		return openSng(e.Path)
	}
	return OpenFolder(e.Path)
}

func readSong(mid, chart []byte, ini *song.Ini) (*song.Song, bool, error) {
	if mid != nil {
		s, err := song.ReadMidi(mid, ini)
		return s, false, err
	}
	if chart != nil {
		return song.ReadChart(string(chart), ini), true, nil
	}
	return nil, false, errors.New("The song has no notes.mid or notes.chart.")
}

// OpenFolder reads a song folder.
func OpenFolder(dir string) (*Loaded, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	iniData, _ := os.ReadFile(filepath.Join(dir, "song.ini"))
	var mid, chart []byte
	l := &Loaded{}
	for _, f := range ents {
		if f.IsDir() {
			continue
		}
		n := strings.ToLower(f.Name())
		ext := filepath.Ext(n)
		switch {
		case n == "notes.mid":
			mid, err = os.ReadFile(filepath.Join(dir, f.Name()))
		case n == "notes.chart":
			chart, err = os.ReadFile(filepath.Join(dir, f.Name()))
		case AudioExt[ext] && !SkipStems[strings.TrimSuffix(n, ext)]:
			var b []byte
			b, err = os.ReadFile(filepath.Join(dir, f.Name()))
			l.Audio = append(l.Audio, b)
			l.AudioNames = append(l.AudioNames, n)
		}
		if err != nil {
			return nil, err
		}
	}
	l.Song, l.FromChart, err = readSong(mid, chart, song.ReadIni(iniData))
	if err != nil {
		return nil, err
	}
	return l, nil
}

func openSng(path string) (*Loaded, error) {
	pkg, err := sng.Open(path)
	if err != nil {
		return nil, err
	}
	ini := &song.Ini{}
	keys := make([]string, 0, len(pkg.Metadata))
	for k := range pkg.Metadata {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ini.Set(k, pkg.Metadata[k])
	}
	read := func(n string) []byte {
		if _, ok := pkg.Files[n]; !ok {
			return nil
		}
		b, _ := pkg.Read(n)
		return b
	}
	l := &Loaded{Edits: ParseEdits(read(EditsFile))}
	for _, n := range pkg.Names {
		ext := filepath.Ext(n)
		if AudioExt[ext] && !SkipStems[strings.TrimSuffix(n, ext)] && !l.Edits.IsRemoved(n) {
			l.Audio = append(l.Audio, read(n))
			l.AudioNames = append(l.AudioNames, n)
		}
	}
	l.Song, l.FromChart, err = readSong(read("notes.mid"), read("notes.chart"), ini)
	if err != nil {
		return nil, err
	}
	return l, nil
}

// Delay is the song.ini audio delay in seconds (chart time t plays the audio at t + delay).
func Delay(ini *song.Ini) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(ini.Get("delay")), 64)
	if err != nil {
		return 0
	}
	return float64(int64(f)) / 1000
}
