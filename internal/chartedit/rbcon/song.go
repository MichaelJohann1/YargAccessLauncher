package rbcon

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Song is one song in a songs.dta (YARG.Core DTAEntry).
type Song struct {
	Node                                       string // the node name, YARG's key for the song
	Name, Artist, Album, Genre, SubGenre       string
	Charter, CoveredBy, Source, VocalGender    string
	Year, AlbumTrack, SongLength               int
	PreviewStart, PreviewEnd                   int
	HasYear, HasAlbumTrack, HasPreview, HasLen bool
	Location                                   string // like songs/name/name: the .mid and .mogg without extension
	Tracks                                     map[string][]int
	Crowd                                      []int
	Pans, Vols                                 []float64
	Hopo                                       int // 0: not set
	Ranks                                      map[string]int
}

// SubName is the song's folder name (location songs/<sub>/<sub>), or "".
func (s *Song) SubName() string {
	if len(s.Location) <= 6 {
		return ""
	}
	rest := s.Location[6:]
	i := strings.IndexByte(rest, '/')
	if i <= 0 {
		return ""
	}
	return rest[:i]
}

var rankNames = map[string]string{
	"drum": "drums", "drums": "drums", "guitar": "guitar", "bass": "bass", "vocals": "vocals", "keys": "keys",
	"realGuitar": "real_guitar", "real_guitar": "real_guitar", "realBass": "real_bass", "real_bass": "real_bass",
	"realKeys": "real_keys", "real_keys": "real_keys", "realDrums": "real_drums", "real_drums": "real_drums",
	"harmVocals": "vocal_harm", "vocal_harm": "vocal_harm", "band": "band",
}

// ReadSongs reads every song in a songs.dta, in file order. Songs without a name or a song location are
// left out (YARG skips them too).
func ReadSongs(dta []byte) []Song {
	var out []Song
	for _, n := range ParseDTA(dta) {
		if s, ok := readSong(dta, n); ok {
			out = append(out, s)
		}
	}
	return out
}

func readSong(dta []byte, n *Node) (Song, bool) {
	s := Song{Node: n.Name(), Tracks: map[string][]int{}, Ranks: map[string]int{}}
	latin1 := false
	if e := n.Child("encoding"); e != nil && len(e.Values()) > 0 {
		latin1 = strings.EqualFold(string(e.Values()[0].Text), "latin1")
	}
	text := func(c *Node) string {
		if v := c.Values(); len(v) > 0 && !v[0].IsList {
			return decodeText(v[0].Text, latin1)
		}
		return ""
	}
	first := func(c *Node) (int, bool) {
		v := c.Values()
		if len(v) == 0 {
			return 0, false
		}
		if v[0].IsList && len(v[0].List) > 0 {
			return atoi(v[0].List[0])
		}
		return atoi(v[0])
	}
	for _, c := range n.Values() {
		if !c.IsList {
			continue
		}
		switch c.Name() {
		case "name":
			s.Name = text(c)
		case "artist":
			s.Artist = text(c)
		case "covered_by":
			s.CoveredBy = text(c)
		case "album_name":
			s.Album = text(c)
		case "genre":
			s.Genre = text(c)
		case "sub_genre":
			s.SubGenre = strings.TrimPrefix(text(c), "subgenre_")
		case "author":
			s.Charter = text(c)
		case "vocal_gender":
			s.VocalGender = text(c)
		case "game_origin":
			v := c.Values()
			if len(v) > 0 && string(v[0].Text) == "#ifdef" {
				s.Source = "customs"
				if len(v) > 2 && string(v[1].Text) == "CUSTOMSOURCE" {
					s.Source = string(v[2].Text)
				}
			} else {
				s.Source = text(c)
			}
		case "year_released":
			s.Year, s.HasYear = first(c)
		case "album_track_number":
			s.AlbumTrack, s.HasAlbumTrack = first(c)
		case "song_length":
			s.SongLength, s.HasLen = first(c)
		case "preview":
			if p := ints(c.Values()); len(p) >= 2 {
				s.PreviewStart, s.PreviewEnd, s.HasPreview = p[0], p[1], true
			}
		case "rank":
			for _, r := range c.Values() {
				if key, ok := rankNames[r.Name()]; ok {
					if v, ok := first(r); ok {
						s.Ranks[key] = v
					}
				}
			}
		case "song":
			readAudio(&s, c)
		}
	}
	if s.Charter == "" {
		// YARG takes the charter from a ";Song authored by" comment line when there is no author: the
		// last such line from the song's start to the end of the file.
		const tag = ";Song authored by "
		for _, line := range bytes.Split(dta[n.Start:], []byte("\n")) {
			line = bytes.TrimRight(line, "\r")
			if bytes.HasPrefix(line, []byte(tag)) {
				s.Charter = decodeText(line[len(tag):], latin1)
			}
		}
	}
	return s, s.Name != "" && s.Location != "" && s.SubName() != ""
}

func readAudio(s *Song, c *Node) {
	for _, k := range c.Values() {
		if !k.IsList {
			continue
		}
		switch k.Name() {
		case "name":
			if v := k.Values(); len(v) > 0 && !v[0].IsList {
				s.Location = string(v[0].Text)
			}
		case "tracks":
			for _, group := range k.Values() {
				// ((drum (0 1)) (bass 2) ...), or (drum (0 1)) directly.
				items := []*Node{group}
				if group.IsList && len(group.List) > 0 && group.List[0].IsList {
					items = group.List
				}
				for _, t := range items {
					if name := t.Name(); name != "" {
						s.Tracks[name] = ints(t.Values())
					}
				}
			}
		case "crowd_channels":
			s.Crowd = ints(k.Values())
		case "pans":
			s.Pans = numbers(k.Values())
		case "vols":
			s.Vols = numbers(k.Values())
		case "hopo_threshold":
			if v := ints(k.Values()); len(v) > 0 {
				s.Hopo = v[0]
			}
		}
	}
}

// The rank tiers (YARG.Core RBCONEntry): a part's difficulty is how many of these its rank reaches.
var (
	bandMap      = []int{163, 215, 243, 267, 292, 345}
	guitarMap    = []int{139, 176, 221, 267, 333, 409}
	drumMap      = []int{124, 151, 178, 242, 345, 448}
	realGuitarMp = []int{150, 205, 264, 323, 382, 442}
	realKeysMap  = []int{153, 211, 269, 327, 385, 443}
)

func tier(rank int, m []int) int {
	n := 0
	for _, v := range m {
		if v <= rank {
			n++
		}
	}
	return n
}

// Difficulties is the song.ini difficulty for each part (diff_* key to 0-6), converted the way YARG
// converts Rock Band ranks, with its fallbacks (a guitar rank gives pro guitar a difficulty too, and so
// on). A rank of 0 means the song has no such part, so it gets none.
func (s *Song) Difficulties() map[string]int {
	r := func(k string) int {
		if v, ok := s.Ranks[k]; ok && v > 0 {
			return v
		}
		return -1
	}
	d := map[string]int{}
	set := func(k string, v int) { d[k] = v }
	unset := func(k string) bool { _, ok := d[k]; return !ok }
	if v := r("drums"); v > -1 {
		set("diff_drums", tier(v, drumMap))
		if unset("diff_drums_real") {
			set("diff_drums_real", d["diff_drums"])
		}
	}
	if v := r("guitar"); v > -1 {
		set("diff_guitar", tier(v, guitarMap))
		if unset("diff_guitar_real") {
			set("diff_guitar_real", d["diff_guitar"])
		}
	}
	if v := r("bass"); v > -1 {
		set("diff_bass", tier(v, guitarMap))
		if unset("diff_bass_real") {
			set("diff_bass_real", d["diff_guitar"]) // YARG copies the guitar value here
			if unset("diff_guitar") {
				delete(d, "diff_bass_real")
			}
		}
	}
	if v := r("vocals"); v > -1 {
		set("diff_vocals", tier(v, guitarMap))
		if unset("diff_vocals_harm") {
			set("diff_vocals_harm", d["diff_vocals"])
		}
	}
	if v := r("keys"); v > -1 {
		set("diff_keys", tier(v, guitarMap))
		if unset("diff_keys_real") {
			set("diff_keys_real", d["diff_keys"])
		}
	}
	if v := r("real_guitar"); v > -1 {
		set("diff_guitar_real", tier(v, realGuitarMp))
		if unset("diff_guitar") {
			set("diff_guitar", d["diff_guitar_real"])
		}
	}
	if v := r("real_bass"); v > -1 {
		set("diff_bass_real", tier(v, realGuitarMp))
		if unset("diff_bass") {
			set("diff_bass", d["diff_bass_real"])
		}
	}
	if v := r("real_keys"); v > -1 {
		set("diff_keys_real", tier(v, realKeysMap))
		if unset("diff_keys") {
			set("diff_keys", d["diff_keys_real"])
		}
	}
	if v := r("real_drums"); v > -1 {
		set("diff_drums_real", tier(v, drumMap))
		if unset("diff_drums") {
			set("diff_drums", d["diff_drums_real"])
		}
	}
	if v := r("vocal_harm"); v > -1 {
		set("diff_vocals_harm", tier(v, drumMap))
		if unset("diff_vocals") {
			set("diff_vocals", d["diff_vocals_harm"])
		}
	}
	if v := r("band"); v > -1 {
		set("diff_band", tier(v, bandMap))
	}
	return d
}

// diffOrder is the order the difficulties go into song.ini.
var diffOrder = []string{"diff_band", "diff_guitar", "diff_guitar_real", "diff_bass", "diff_bass_real",
	"diff_drums", "diff_drums_real", "diff_keys", "diff_keys_real", "diff_vocals", "diff_vocals_harm"}

// Ini is the song's details as a song.ini. Rock Band charts are MIDI with pro drums, a sustain cutoff
// and HOPO distance of a third of a beat; those are song.ini's MIDI defaults, so only a HOPO threshold
// the song sets is written.
func (s *Song) Ini() *song.Ini {
	in := &song.Ini{}
	put := func(k, v string) {
		if v != "" {
			in.Set(k, v)
		}
	}
	put("name", s.Name)
	put("artist", s.Artist)
	put("album", s.Album)
	put("genre", s.Genre)
	put("sub_genre", s.SubGenre)
	if s.HasYear {
		put("year", strconv.Itoa(s.Year))
	}
	put("charter", s.Charter)
	if s.HasAlbumTrack {
		put("album_track", strconv.Itoa(s.AlbumTrack))
	}
	if s.HasPreview {
		put("preview_start_time", strconv.Itoa(s.PreviewStart))
		put("preview_end_time", strconv.Itoa(s.PreviewEnd))
	}
	if s.HasLen {
		put("song_length", strconv.Itoa(s.SongLength))
	}
	if s.Hopo > 0 {
		put("hopo_frequency", strconv.Itoa(s.Hopo))
	}
	d := s.Difficulties()
	for _, k := range diffOrder {
		if v, ok := d[k]; ok {
			in.Set(k, strconv.Itoa(v))
		}
	}
	return in
}

// Stem is one stem of a mogg: the channels mixed into it, each with its left and right gain.
type Stem struct {
	Name        string // drums, bass, guitar, keys, vocals, crowd or song
	Channels    []int
	Left, Right []float64
}

// Stems is how the mogg's channels make the song's stems (RBCONEntry.CalculateStemValues): each
// channel's gain is its volume in decibels, panned by its pan (-1 left to 1 right). Channels no part
// or the crowd uses are the song stem.
func (s *Song) Stems() []Stem {
	used := make([]bool, len(s.Pans))
	make1 := func(name string, chans []int) *Stem {
		st := Stem{Name: name}
		for _, ch := range chans {
			if ch < 0 || ch >= len(s.Pans) {
				continue
			}
			vol := 0.0
			if ch < len(s.Vols) {
				vol = s.Vols[ch]
			}
			angle := (s.Pans[ch] + 1) * math.Pi / 4
			g := math.Pow(10, vol/20)
			st.Channels = append(st.Channels, ch)
			st.Left = append(st.Left, g*math.Cos(angle))
			st.Right = append(st.Right, g*math.Sin(angle))
			used[ch] = true
		}
		if len(st.Channels) == 0 {
			return nil
		}
		return &st
	}
	var out []Stem
	add := func(st *Stem) {
		if st != nil {
			out = append(out, *st)
		}
	}
	for _, p := range []struct{ track, name string }{{"drum", "drums"}, {"bass", "bass"}, {"guitar", "guitar"},
		{"keys", "keys"}, {"vocals", "vocals"}} {
		add(make1(p.name, s.Tracks[p.track]))
	}
	add(make1("crowd", s.Crowd))
	var rest []int
	for i, u := range used {
		if !u {
			rest = append(rest, i)
		}
	}
	add(make1("song", rest))
	return out
}
