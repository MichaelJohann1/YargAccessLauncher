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

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/rbcon"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// AudioExt is the audio files a song can have; SkipStems are ones the editor doesn't play.
var (
	AudioExt  = map[string]bool{".opus": true, ".ogg": true, ".mp3": true, ".wav": true, ".flac": true}
	SkipStems = map[string]bool{"preview": true, "crowd": true}
)

// Entry is one chart in the list.
type Entry struct {
	Path                  string // the song folder, the .sng file, or the Rock Band CON file
	Sng                   bool
	Name, Artist, Charter string
	Parts                 []string
	RB                    *RBRef // a Rock Band song; nil for the rest
}

// RBRef is where a Rock Band song is: in a packed CON file, or in an extracted folder with a
// songs.dta, and which song of that songs.dta it is.
type RBRef struct {
	CON   string // the CON file, or "" for an extracted folder
	Root  string // the folder with songs.dta (extracted songs)
	Node  string // the song's node name in songs.dta
	Index int    // its place in songs.dta
}

// Folder is the folder the chart is in (the folder that holds a .sng or CON file).
func (e Entry) Folder() string {
	if e.Sng || (e.RB != nil && e.RB.CON != "") {
		return filepath.Dir(e.Path)
	}
	return e.Path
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
// song when it has notes.mid or notes.chart. Rock Band songs are listed one per songs.dta song, from
// packed CON files (any name) and extracted folders with a songs.dta. The official setlist (.yargsong),
// pro upgrades and song updates aren't listed.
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
				switch strings.ToLower(d.Name()) {
				case "songs_updates", "songs_upgrades":
					return filepath.SkipDir
				}
				if chartFile(p) != "" {
					out = append(out, entryFromIni(p, false, iniMap(filepath.Join(p, "song.ini"))))
				}
				if dta, err := os.ReadFile(filepath.Join(p, "songs.dta")); err == nil {
					out = append(out, rbEntries(dta, "", p)...)
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			switch {
			case ext == ".sng":
				if meta, err := sng.ReadMetadata(p); err == nil {
					out = append(out, entryFromIni(p, true, meta))
				}
			case !notCON[ext] && rbcon.IsCON(p):
				if con, err := rbcon.OpenCON(p); err == nil {
					if dta, err := con.ReadFile("songs/songs.dta"); err == nil && dta != nil {
						out = append(out, rbEntries(dta, p, "")...)
					}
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

// notCON is file types that are never CON files, so the scan doesn't open them to look.
var notCON = map[string]bool{".mid": true, ".midi": true, ".chart": true, ".ini": true, ".png": true, ".jpg": true,
	".jpeg": true, ".ogg": true, ".opus": true, ".mp3": true, ".wav": true, ".flac": true, ".mogg": true,
	".dta": true, ".txt": true, ".yargsong": true, ".mp4": true, ".webm": true, ".json": true, ".xml": true,
	".png_xbox": true, ".png_ps3": true, ".milo_xbox": true, ".exe": true, ".dll": true, ".pdf": true}

// rbEntries is a songs.dta's songs as list entries (con is the CON file, or root the extracted folder).
func rbEntries(dta []byte, con, root string) []Entry {
	var out []Entry
	for i, s := range rbcon.ReadSongs(dta) {
		path := con
		if con == "" {
			path = filepath.Join(root, s.SubName())
		}
		e := entryFromIni(path, false, s.Ini().Map())
		e.RB = &RBRef{CON: con, Root: root, Node: s.Node, Index: i}
		out = append(out, e)
	}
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
	// Mogg is a Rock Band song's audio, which is one multichannel file split into stems.
	Mogg *Mogg
	// Art is a Rock Band song's album art as a PNG, or nil.
	Art []byte
}

// Mogg is a Rock Band song's audio: the Ogg Vorbis data (nil when it can't be played) and how its
// channels make stems. Encrypted says the audio is encrypted, so the chart opens without it.
type Mogg struct {
	Ogg       []byte
	Stems     []rbcon.Stem
	Encrypted bool
}

// NoAudio is what to tell the user when a Rock Band song opens without its audio, or "".
func (m *Mogg) NoAudio() string {
	switch {
	case m == nil || m.Ogg != nil:
		return ""
	case m.Encrypted:
		return "This song's audio is encrypted, so it opens without audio."
	}
	return "This song's audio could not be read, so it opens without audio."
}

// Open reads a chart and its audio.
func Open(e Entry) (*Loaded, error) {
	if e.RB != nil {
		return openRB(e)
	}
	if e.Sng {
		return openSng(e.Path)
	}
	return OpenFolder(e.Path)
}

// openRB reads a Rock Band song: its MIDI, its song details from songs.dta, its mogg (when it isn't
// encrypted) and its album art.
func openRB(e Entry) (*Loaded, error) {
	var con *rbcon.CON
	var dta []byte
	var err error
	if e.RB.CON != "" {
		if con, err = rbcon.OpenCON(e.RB.CON); err != nil {
			return nil, err
		}
		dta, err = con.ReadFile("songs/songs.dta")
	} else {
		dta, err = os.ReadFile(filepath.Join(e.RB.Root, "songs.dta"))
	}
	if err != nil {
		return nil, err
	}
	songs := rbcon.ReadSongs(dta)
	var s *rbcon.Song
	if e.RB.Index < len(songs) && songs[e.RB.Index].Node == e.RB.Node {
		s = &songs[e.RB.Index]
	} else {
		for i := range songs {
			if songs[i].Node == e.RB.Node {
				s = &songs[i]
				break
			}
		}
	}
	if s == nil {
		return nil, errors.New("The song is no longer in its songs.dta.")
	}
	sub := s.SubName()
	read := func(name string) []byte {
		var b []byte
		if con != nil {
			b, _ = con.ReadFile(name)
		} else {
			b, _ = os.ReadFile(filepath.Join(e.RB.Root, filepath.FromSlash(strings.TrimPrefix(name, "songs/"))))
		}
		return b
	}
	base := s.Location
	if con == nil {
		base = "songs/" + sub + "/" + sub
	}
	mid := read(base + ".mid")
	if mid == nil {
		return nil, errors.New("The song's MIDI file was not found.")
	}
	l := &Loaded{Mogg: &Mogg{Stems: s.Stems()}}
	if mogg := read(base + ".mogg"); mogg != nil {
		ogg, err := rbcon.MoggOgg(mogg)
		l.Mogg.Ogg, l.Mogg.Encrypted = ogg, errors.Is(err, rbcon.ErrEncrypted)
	}
	l.Art = rbcon.ArtPNG(read("songs/" + sub + "/gen/" + sub + "_keep.png_xbox"))
	l.Song, err = song.ReadMidi(mid, s.Ini())
	if err != nil {
		return nil, err
	}
	return l, nil
}

func readSong(mid, chart []byte, ini *song.Ini) (*song.Song, bool, error) {
	if mid != nil {
		s, err := song.ReadMidi(mid, ini)
		return s, false, err
	}
	if chart != nil {
		return song.ReadChart(chartfile.DecodeChart(chart), ini), true, nil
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
