// Package project is the chart editor's projects: each one .sng file under "Chart Projects" next to
// the launcher's exe, holding notes.mid, the audio and stems, and song.ini's entries as the
// package's metadata. The editor's own state (cursor, part) is kept apart, in the launcher's
// settings folder, so the .sng holds only the song.
package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// Root is the projects folder; a variable so tests can point it elsewhere.
var Root = defaultRoot()

func defaultRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "Chart Projects"
	}
	return filepath.Join(filepath.Dir(exe), "Chart Projects")
}

// StateDir is where each project's editor state is kept; a variable so tests can point it elsewhere.
var StateDir = defaultStateDir()

func defaultStateDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(Root, ".editor")
	}
	return filepath.Join(d, "YargAccessLauncher", "chart-projects")
}

// State is the editor's state in a project.
type State struct {
	Cursor  int       `json:"cursor"`
	Grid    int       `json:"grid"`
	Part    string    `json:"part"`
	Diff    int       `json:"difficulty"`
	Created time.Time `json:"created"`
	Edited  time.Time `json:"edited"`
}

func statePath(file string) string {
	return filepath.Join(StateDir, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))+".json")
}

// Prefs are the editor's settings for every song, kept next to the state folder.
type Prefs struct {
	QuietStage bool `json:"quietStageEvents"` // don't speak stage events while playing
	// Play mode; empty or 0 is the default.
	PlayStyle  string `json:"playStyle"`           // "hear" or "repeat"
	CallLength int    `json:"playCallLength"`      // Listen and Repeat bars: 1, 2 or 4
	CueRepeats string `json:"playCueRepeats"`      // "on" or "off"
	LeadMs     int    `json:"playLookAheadMs"`     // Look-ahead: guitar, bass and keys
	DrumLeadMs int    `json:"playDrumLookAheadMs"` // Drums Look-ahead
	WindowMs   int    `json:"playWindowMs"`        // timing window either side; 0 is 70
	// The Editor tab of F3.
	Metronome     bool `json:"metronome"`
	NoteSoundsOff bool `json:"noteSoundsOff"` // note sounds while playing are off
	// CalibrationMs is how late a key press lands after the sound it answers (the sound card's
	// delay and the player's): play mode judges presses this much earlier. Set by Calibrate timing
	// on the launcher's Settings tab.
	CalibrationMs int `json:"calibrationMs"`
	// ScoreSounds is what plays an imported score: "download" (the downloaded instrument sounds),
	// "builtin" (the built-in sounds) or empty (ask when the instrument sounds are not downloaded).
	ScoreSounds string `json:"scoreSounds"`
}

func prefsPath() string { return filepath.Join(filepath.Dir(StateDir), "chart-editor.json") }

// ReadPrefs reads the editor's settings; none is the defaults.
func ReadPrefs() Prefs {
	var p Prefs
	if b, err := os.ReadFile(prefsPath()); err == nil {
		json.Unmarshal(b, &p)
	}
	return p
}

// WritePrefs writes the editor's settings.
func WritePrefs(p Prefs) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(prefsPath()), 0o755)
	return os.WriteFile(prefsPath(), b, 0o644)
}

// ReadState reads a project's state; none is the zero state.
func ReadState(file string) State {
	var st State
	if b, err := os.ReadFile(statePath(file)); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

// WriteState writes a project's state.
func WriteState(file string, st State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(StateDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(statePath(file), b, 0o644)
}

// Info is one project in the list.
type Info struct {
	File         string
	Name, Artist string
	Edited       time.Time
	Parts        []string
}

// List is every project, the last edited first.
func List() []Info {
	ents, _ := os.ReadDir(Root)
	var out []Info
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".sng") {
			continue
		}
		file := filepath.Join(Root, e.Name())
		meta, err := sng.ReadMetadata(file)
		if err != nil {
			continue
		}
		st := ReadState(file)
		if st.Edited.IsZero() {
			if fi, err := e.Info(); err == nil {
				st.Edited = fi.ModTime()
			}
		}
		info := Info{File: file, Name: meta["name"], Artist: meta["artist"], Edited: st.Edited}
		if info.Name == "" {
			info.Name = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		}
		if mid, err := sng.ReadOne(file, "notes.mid"); err == nil {
			ini := &song.Ini{}
			for k, v := range meta {
				ini.Set(k, v)
			}
			if s, err := song.ReadMidi(mid, ini); err == nil {
				info.Parts = ChartedParts(s)
			}
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Edited.After(out[j].Edited) })
	return out
}

// partNames is the part keys with their names, in order.
var partNames = []struct{ key, name, ini string }{
	{"guitar", "guitar", "diff_guitar"}, {"guitarcoop", "co-op guitar", "diff_guitar_coop"}, {"rhythm", "rhythm", "diff_rhythm"},
	{"bass", "bass", "diff_bass"}, {"keys", "keys", "diff_keys"}, {"drums", "drums", "diff_drums"}, {"prokeys", "pro keys", "diff_keys_real"},
	{"vocals", "vocals", "diff_vocals"}, {"harm1", "harmonies", "diff_vocals_harm"},
}

// ChartedParts is the parts of a song with notes, by name.
func ChartedParts(s *song.Song) []string {
	var out []string
	for _, p := range partNames {
		if hasNotes(s, p.key) {
			out = append(out, p.name)
		}
	}
	return out
}

// PartRating is a charted part's skill rating in song.ini (0 to 6, the tiers YARG shows).
type PartRating struct{ Name, Ini string }

// Ratings is the rating entry of every part with notes.
func Ratings(s *song.Song) []PartRating {
	var out []PartRating
	for _, p := range partNames {
		if hasNotes(s, p.key) {
			out = append(out, PartRating{p.name, p.ini})
		}
	}
	return out
}

func hasNotes(s *song.Song, key string) bool {
	switch key {
	case "drums":
		if s.Drums != nil {
			for _, d := range s.Drums.Diffs {
				if len(d) > 0 {
					return true
				}
			}
		}
	case "prokeys":
		for _, k := range s.Keys {
			if k != nil && len(k.Notes) > 0 {
				return true
			}
		}
	case "vocals", "harm1":
		if t := s.Vocals[key]; t != nil && len(t.Notes) > 0 {
			return true
		}
	default:
		if t := s.Five[key]; t != nil {
			for _, d := range t.Diffs {
				if d != nil && len(d.Gems) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// UpdateIni fills song.ini's entries the game needs from the chart: a difficulty for every part with
// notes (0 when it had none), and the song length in milliseconds when known.
func UpdateIni(s *song.Song, audioSeconds float64) {
	for _, p := range partNames {
		if !hasNotes(s, p.key) {
			continue
		}
		if v, err := strconv.Atoi(strings.TrimSpace(s.Ini.Get(p.ini))); err != nil || v < 0 {
			s.Ini.Set(p.ini, "0")
		}
	}
	if audioSeconds > 0 {
		s.Ini.Set("song_length", strconv.Itoa(int(audioSeconds*1000)))
	}
}

var badChars = strings.NewReplacer("<", "", ">", "", ":", "", `"`, "", "/", "", `\`, "", "|", "", "?", "", "*", "")

// FileName is "Artist - Song" with the characters Windows doesn't allow removed (no extension).
func FileName(artist, name string) string {
	n := strings.TrimSpace(name)
	if a := strings.TrimSpace(artist); a != "" {
		n = a + " - " + n
	}
	n = strings.TrimRight(strings.TrimSpace(badChars.Replace(n)), ". ")
	if n == "" {
		n = "Untitled"
	}
	return n
}

// freeFile is a .sng path under Root that doesn't exist yet: name, then "name (2)" and so on.
func freeFile(name string) string {
	file := filepath.Join(Root, name+".sng")
	for i := 2; ; i++ {
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			return file
		}
		file = filepath.Join(Root, fmt.Sprintf("%s (%d).sng", name, i))
	}
}

// chartFiles is the files a package keeps apart from the audio and art: they are made from the song.
var chartFiles = map[string]bool{"notes.mid": true, "notes.chart": true, "song.ini": true}

// write packs a song and its other files (audio, stems, album art) into file.
func write(file string, s *song.Song, others []sng.Packed) error {
	files := []sng.Packed{{Name: "notes.mid", Data: s.MIDI()}}
	for _, f := range others {
		if !chartFiles[strings.ToLower(f.Name)] {
			files = append(files, f)
		}
	}
	return sng.Write(file, s.Ini.Pairs(), files)
}

// Save writes the song into its project file, keeping the audio and art already packed.
func Save(file string, s *song.Song) error {
	pkg, err := sng.Open(file)
	if err != nil {
		return err
	}
	return write(file, s, pkg.ReadAll())
}

// YargAudio is the audio formats YARG plays (YARG.Core IniAudio.SupportedFormats). FLAC is not one.
var YargAudio = map[string]bool{".opus": true, ".ogg": true, ".mp3": true, ".wav": true, ".aiff": true}

// StemNames is every stem file name YARG plays, without the extension, and the part each is.
var StemNames = []struct{ Name, Part string }{
	{"song", "the full song, or everything without a stem of its own"},
	{"guitar", "lead guitar"}, {"bass", "bass"}, {"rhythm", "rhythm guitar"}, {"keys", "keys and pro keys"},
	{"vocals", "vocals"}, {"vocals_1", "vocals, first part"}, {"vocals_2", "vocals, second part"},
	{"drums", "drums, all of the kit"}, {"drums_1", "drums: kick"}, {"drums_2", "drums: snare"},
	{"drums_3", "drums: toms"}, {"drums_4", "drums: cymbals"},
	{"crowd", "crowd noise"}, {"preview", "the song preview in the song list"},
}

var artNames = map[string]bool{"album.png": true, "album.jpg": true, "album.jpeg": true, "background.png": true,
	"background.jpg": true, "background.jpeg": true}

// CheckFile says what is wrong with a file name for a song package: a format YARG can't play, or a
// stem name YARG doesn't know (so it would never play). "" when it is fine.
func CheckFile(name string) string {
	n := strings.ToLower(filepath.Base(name))
	ext := filepath.Ext(n)
	if artNames[n] {
		return ""
	}
	if ext == ".flac" {
		return n + ": YARG can't play FLAC. Convert it to OGG, Opus, MP3 or WAV first"
	}
	if !YargAudio[ext] {
		return ""
	}
	base := strings.TrimSuffix(n, ext)
	for _, s := range StemNames {
		if s.Name == base {
			return ""
		}
	}
	return n + ": YARG won't play it under this name. Rename it to the part it is, like guitar" + ext + " or drums" + ext
}

// NewOptions is the new project wizard's answers.
type NewOptions struct {
	Audio                                     string   // the song's audio file
	Stems                                     []string // optional stems
	Name, Artist, Album, Genre, Year, Charter string
	BPM                                       float64
	Num, Den                                  int
}

// Create makes a new project and returns its file. The song's audio is packed as song.<ext> and
// each stem under its own file name.
func Create(o NewOptions) (string, error) {
	if !YargAudio[strings.ToLower(filepath.Ext(o.Audio))] {
		return "", errors.New("Choose an OGG, Opus, MP3 or WAV file for the song. YARG can't play FLAC: convert it first.")
	}
	if err := checkFiles(o.Stems); err != nil {
		return "", err
	}
	if err := os.MkdirAll(Root, 0o755); err != nil {
		return "", err
	}
	var others []sng.Packed
	used := map[string]bool{}
	add := func(path, name string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for used[name] {
			name = "stem-" + name
		}
		used[name] = true
		others = append(others, sng.Packed{Name: name, Data: b})
		return nil
	}
	if err := add(o.Audio, "song"+strings.ToLower(filepath.Ext(o.Audio))); err != nil {
		return "", err
	}
	for _, st := range o.Stems {
		if err := add(st, strings.ToLower(filepath.Base(st))); err != nil {
			return "", err
		}
	}
	s := song.New()
	if o.BPM > 0 {
		s.Tempos[0].US = int(60e6/o.BPM + 0.5)
	}
	if o.Num > 0 && o.Den > 0 {
		s.Sigs[0] = song.Sig{Tick: 0, Num: o.Num, Den: o.Den}
	}
	for _, kv := range [][2]string{{"name", o.Name}, {"artist", o.Artist}, {"album", o.Album}, {"genre", o.Genre},
		{"year", o.Year}, {"charter", o.Charter}, {"delay", "0"}} {
		s.Ini.Set(kv[0], kv[1])
	}
	file := freeFile(FileName(o.Artist, o.Name))
	if err := write(file, s, others); err != nil {
		return "", err
	}
	now := time.Now()
	WriteState(file, State{Grid: 5, Part: "guitar", Diff: song.Expert, Created: now, Edited: now})
	return file, nil
}

// Import copies an existing chart into a new project (Edit as project): its notes (a notes.chart
// becomes MIDI), its song.ini entries and every other file in it (audio, stems, art, video). The
// original is never changed.
func Import(e library.Entry) (string, error) {
	file, _, err := ImportWith(e, nil, 0)
	return file, err
}

// MoggDecoder splits a Rock Band song's audio into its stems: 16-bit stereo samples at the rate given
// to ImportWith, and a file name for each.
type MoggDecoder func(m *library.Mogg) ([][]int16, []string, error)

// ImportWith is Import with a decoder for Rock Band audio. A Rock Band song's project gets its MIDI,
// a song.ini made from its songs.dta, its stems as WAV files and its album art; note says why it has
// no audio when it has none (the audio is encrypted, say).
func ImportWith(e library.Entry, decode MoggDecoder, rate int) (file, note string, err error) {
	l, err := library.Open(e)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(Root, 0o755); err != nil {
		return "", "", err
	}
	var others []sng.Packed
	switch {
	case l.Mogg != nil:
		note = l.Mogg.NoAudio()
		if l.Mogg.Ogg != nil {
			if decode == nil {
				return "", "", errors.New("Rock Band audio can't be decoded here.")
			}
			stems, names, err := decode(l.Mogg)
			if err != nil {
				return "", "", err
			}
			for i, st := range stems {
				others = append(others, sng.Packed{Name: names[i], Data: WAV(st, rate)})
			}
			l.Mogg.Ogg = nil
		}
		if l.Art != nil {
			others = append(others, sng.Packed{Name: "album.png", Data: l.Art})
		}
	case e.Sng:
		pkg, err := sng.Open(e.Path)
		if err != nil {
			return "", "", err
		}
		others = pkg.ReadAll()
	default:
		ents, err := os.ReadDir(e.Path)
		if err != nil {
			return "", "", err
		}
		for _, f := range ents {
			if f.IsDir() || len(f.Name()) > 255 {
				continue
			}
			b, err := os.ReadFile(filepath.Join(e.Path, f.Name()))
			if err != nil {
				return "", "", err
			}
			others = append(others, sng.Packed{Name: strings.ToLower(f.Name()), Data: b})
		}
	}
	file = freeFile(FileName(l.Song.Ini.Get("artist"), firstNonEmpty(l.Song.Ini.Get("name"), e.Name)))
	if err := write(file, l.Song, others); err != nil {
		return "", "", err
	}
	now := time.Now()
	WriteState(file, State{Grid: 5, Diff: song.Expert, Created: now, Edited: now})
	return file, note, nil
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

// moveState moves a project's editor state to its new file name.
func moveState(from, to string) {
	if b, err := os.ReadFile(statePath(from)); err == nil {
		os.MkdirAll(StateDir, 0o755)
		if os.WriteFile(statePath(to), b, 0o644) == nil && statePath(from) != statePath(to) {
			os.Remove(statePath(from))
		}
	}
}

// Rename gives a project a new song name: the name in the package and the file name.
func Rename(file, name string) (string, error) {
	pkg, err := sng.Open(file)
	if err != nil {
		return file, err
	}
	ini := &song.Ini{}
	for _, k := range sortedKeys(pkg.Metadata) {
		ini.Set(k, pkg.Metadata[k])
	}
	ini.Set("name", name)
	if err := sng.Write(file, ini.Pairs(), pkg.ReadAll()); err != nil {
		return file, err
	}
	target := FileName(ini.Get("artist"), name)
	if strings.EqualFold(target+".sng", filepath.Base(file)) {
		return file, nil
	}
	nf := freeFile(target)
	if err := os.Rename(file, nf); err != nil {
		return file, err
	}
	moveState(file, nf)
	movePublished(file, nf)
	return nf, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkFiles is an error naming every file YARG would not play.
func checkFiles(paths []string) error {
	var bad []string
	for _, p := range paths {
		if msg := CheckFile(p); msg != "" {
			bad = append(bad, msg)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return errors.New(strings.Join(bad, ".\n") + ".\n\nStem names YARG plays: song, guitar, bass, rhythm, keys, vocals, vocals_1, vocals_2, drums, drums_1 to drums_4, crowd.")
}

// AddFiles packs more files (stems, album art) into a project under their own lower-case names,
// replacing a packed file of the same name. It returns the names added.
func AddFiles(file string, paths []string) ([]string, error) {
	if err := checkFiles(paths); err != nil {
		return nil, err
	}
	pkg, err := sng.Open(file)
	if err != nil {
		return nil, err
	}
	files := pkg.ReadAll()
	var names []string
	for _, p := range paths {
		n := strings.ToLower(filepath.Base(p))
		if chartFiles[n] || len(n) > 255 {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		replaced := false
		for i := range files {
			if files[i].Name == n {
				files[i].Data, replaced = b, true
			}
		}
		if !replaced {
			files = append(files, sng.Packed{Name: n, Data: b})
		}
		names = append(names, n)
	}
	// A stem deleted in the editor and added again plays again.
	for i := range files {
		if files[i].Name != library.EditsFile {
			continue
		}
		ed := library.ParseEdits(files[i].Data)
		kept := ed.Removed[:0]
		for _, r := range ed.Removed {
			if !slices.Contains(names, strings.ToLower(r)) {
				kept = append(kept, r)
			}
		}
		ed.Removed = kept
		files[i].Data = ed.JSON()
		if ed.Empty() {
			files = slices.Delete(files, i, i+1)
		}
		break
	}
	meta := make([][2]string, 0, len(pkg.Metadata))
	for _, k := range sortedKeys(pkg.Metadata) {
		meta = append(meta, [2]string{k, pkg.Metadata[k]})
	}
	return names, sng.Write(file, meta, files)
}

// Duplicate copies a project to a new file and returns it.
func Duplicate(file string) (string, error) {
	nf := freeFile(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)) + " copy")
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(nf, b, 0o644); err != nil {
		os.Remove(nf)
		return "", err
	}
	if st, err := os.ReadFile(statePath(file)); err == nil {
		os.WriteFile(statePath(nf), st, 0o644)
	}
	return nf, nil
}

// CreateFrom makes a project from a song already charted (an imported score) and its audio files,
// opening on part at Expert, and returns its file.
func CreateFrom(s *song.Song, files []sng.Packed, audioSeconds float64, part string) (string, error) {
	if err := os.MkdirAll(Root, 0o755); err != nil {
		return "", err
	}
	UpdateIni(s, audioSeconds)
	file := freeFile(FileName(s.Ini.Get("artist"), s.Ini.Get("name")))
	if err := write(file, s, files); err != nil {
		return "", err
	}
	now := time.Now()
	WriteState(file, State{Grid: 5, Part: part, Diff: song.Expert, Created: now, Edited: now})
	return file, nil
}
