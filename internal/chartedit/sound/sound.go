// Package sound is the chart editor's sounds: each note with the game's own cue sounds, on its time
// (not ahead, as in play), the woodblock metronome, and the mix of these with the song.
package sound

import (
	"math"
	"sync/atomic"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Voice makes the plays for notes.
type Voice struct {
	five, drums *cuesynth.Bank
	keys        *cuesynth.KeyBank
	metro       *cuesynth.Metronome
	set         *cuesynth.Settings
	sung        map[int]*cuesynth.Sound // vocal tones by MIDI pitch
	perc        *cuesynth.Sound
	judge       [2]*cuesynth.Sound // miss, hit
}

// NewVoice builds the sounds, with the editor's own defaults (it never reads the game's YargAccess
// settings): Play What You Hear, Look-ahead 300 ms, Drums Look-ahead 200 ms, Call Length 2 bars and
// Cue Repeated Notes on.
func NewVoice() *Voice {
	return &Voice{five: cuesynth.NewBank(9, true, 0.3, false), drums: cuesynth.NewBank(9, true, 0.2, true),
		keys: cuesynth.NewKeyBank(), metro: cuesynth.NewMetronome(), set: Defaults()}
}

// Defaults is the settings the editor starts from before F3 changes them.
func Defaults() *cuesynth.Settings {
	s := cuesynth.DefaultSettings()
	s.ListenRepeat = false
	s.LookAheadMs, s.DrumLookAheadMs, s.CallLength = 300, 200, 2
	s.CueRepeats = true
	return s
}

func (v *Voice) play(at float64, s *cuesynth.Sound, pan, vol float64) *cuesynth.Play {
	if v.set.Mono {
		pan = 0
	}
	return &cuesynth.Play{Start: at, Sound: s, Pan: pan, Volume: math.Max(0, math.Min(1, vol*v.set.Master)), FadeOut: 0.005}
}

func (v *Voice) hold(at float64, s *cuesynth.Sound, pan, vol, stop float64) *cuesynth.Play {
	p := v.play(at, s, pan, vol)
	p.Looped, p.Stop, p.HasStop, p.FadeOut = true, stop, true, 0.05
	return p
}

// FiveKind is how a five-fret note sounds: strum, hammer-on, pull-off or tap.
type FiveKind int

const (
	Strum FiveKind = iota
	HammerOn
	PullOff
	Tap
)

// KindOf is a note's sound kind; prevTop is the highest fret of the note before (-1 none, 0 open).
func KindOf(n *chartfile.Note, prevTop int) FiveKind {
	switch n.Kind {
	case chartfile.TAP:
		return Tap
	case chartfile.HOPO:
		if prevTop >= 0 && TopFret(n) < prevTop {
			return PullOff
		}
		return HammerOn
	}
	return Strum
}

// TopFret is a note's highest fret (0 for an open note).
func TopFret(n *chartfile.Note) int {
	top := 0
	for _, f := range n.Frets {
		if f == 0 {
			return 0
		}
		top = max(top, f)
	}
	return top
}

// Fret is one fret's sound: its strike for the kind, and its held hiss to end when it is a sustain.
func (v *Voice) Fret(fret int, kind FiveKind, at, end float64) []*cuesynth.Play {
	vol := v.set.Volume
	data, kv := v.five.Strike[fret], 1.0
	switch kind {
	case HammerOn:
		data, kv = v.five.Hammer[fret], vol("hammeron")
	case PullOff:
		data, kv = v.five.Pull[fret], vol("pulloff")
	case Tap:
		data, kv = v.five.Tap[fret], vol("tap")
	}
	out := []*cuesynth.Play{v.play(at, data, cuesynth.Pans[fret], vol(cuesynth.FretIDs[fret])*kv)}
	if end-at >= cuesynth.MinHold {
		out = append(out, v.hold(at, v.five.Hold[fret], cuesynth.Pans[fret], vol(cuesynth.FretIDs[fret]), end))
	}
	return out
}

// Five is a five-fret note's sounds on its time: each fret, the chord marker, star power.
func (v *Voice) Five(n *chartfile.Note, prevTop int) []*cuesynth.Play {
	kind := KindOf(n, prevTop)
	var out []*cuesynth.Play
	frets := 0
	for _, f := range n.Frets {
		out = append(out, v.Fret(f, kind, n.Time, n.End)...)
		if f > 0 {
			frets++
		}
	}
	if frets > 1 {
		out = append(out, v.play(n.Time, v.five.Chord, 0, 0.8*v.set.Volume("chord")))
	}
	if n.Star {
		out = append(out, v.play(n.Time, v.five.SPNote, 0, 0.8*v.set.Volume("spnote")))
	}
	return out
}

// DrumHit is one pad's sound, softer with a whisper for a ghost, louder with a crack for an accent.
func (v *Voice) DrumHit(h chartfile.DrumHit, mode string, at float64) []*cuesynth.Play {
	id, pan := cuesynth.DrumSound(h.Lane, h.Cymbal, mode)
	vol := v.set.Volume
	level, mark := 0.75, 0
	switch {
	case h.Volume < 0.6:
		level, mark = 0.35, 1
	case h.Volume > 0.9:
		level, mark = 1.0, 2
	}
	out := []*cuesynth.Play{v.play(at, v.drums.Pads[id], pan, level*vol(id))}
	switch mark {
	case 1:
		out = append(out, v.play(at, v.drums.Ghost, pan, 0.9*vol("drumghost")))
	case 2:
		out = append(out, v.play(at, v.drums.Accent, pan, 0.9*vol("drumaccent")))
	}
	return out
}

// Drum is a drum note's pads and star power.
func (v *Voice) Drum(n *chartfile.DrumNote, mode string) []*cuesynth.Play {
	var out []*cuesynth.Play
	for _, h := range n.Hits {
		out = append(out, v.DrumHit(h, mode, n.Time)...)
	}
	if n.Star {
		out = append(out, v.play(n.Time, v.drums.SPNote, 0, 0.8*v.set.Volume("spnote")))
	}
	return out
}

// Key is one pro keys key (0..24) at its own pitch, held to end when long enough.
func (v *Voice) Key(key int, at, end float64) []*cuesynth.Play {
	m, pan := cuesynth.KeyMidi(key), cuesynth.KeyPan(key)
	out := []*cuesynth.Play{v.play(at, v.keys.Strike(m), pan, 0.9*v.set.Volume("keynote"))}
	if end-at >= cuesynth.MinHold {
		out = append(out, v.hold(at, v.keys.Hold(m), pan, v.set.Volume("keynote"), end))
	}
	return out
}

// Keys is a pro keys note's keys and star power.
func (v *Voice) Keys(n *chartfile.KeyNote, tempo *chartfile.TempoMap) []*cuesynth.Play {
	var out []*cuesynth.Play
	for i, k := range n.Keys {
		out = append(out, v.Key(k, n.Time, tempo.Time(n.EndTicks[i]))...)
	}
	if n.Star {
		out = append(out, v.play(n.Time, v.five.SPNote, 0, 0.8*v.set.Volume("spnote")))
	}
	return out
}

// Beats is the metronome from one time to another: the louder block on each bar's first beat.
func (v *Voice) Beats(beats []chartfile.Beat, from, to float64, volume float64) []*cuesynth.Play {
	var out []*cuesynth.Play
	for _, b := range beats {
		if b.Time < from-0.001 || b.Time >= to {
			continue
		}
		s := v.metro.Beat
		if b.First {
			s = v.metro.Measure
		}
		out = append(out, &cuesynth.Play{Start: b.Time, Sound: s, Volume: volume, FadeOut: 0.005})
	}
	return out
}

// Levels are the volumes a playing mix reads on each buffer, so a change is heard at once without
// restarting the playback. Safe to set from another goroutine.
type Levels struct {
	cue, song atomic.Uint64
	gains     []atomic.Uint64
	metroOff  atomic.Bool
}

// SetMetronome turns the metronome layer (Mix.Metro) on or off.
func (l *Levels) SetMetronome(on bool) { l.metroOff.Store(!on) }

// NewLevels is full volume for the cues, the song and n stems.
func NewLevels(n int) *Levels {
	l := &Levels{gains: make([]atomic.Uint64, n)}
	gains := make([]float64, n)
	for i := range gains {
		gains[i] = 1
	}
	l.Set(1, 0.8, gains)
	return l
}

// Set sets the cue and song volumes and each stem's gain (extra gains are ignored).
func (l *Levels) Set(cue, song float64, gains []float64) {
	l.cue.Store(math.Float64bits(cue))
	l.song.Store(math.Float64bits(song))
	for i := range l.gains {
		g := 1.0
		if i < len(gains) {
			g = gains[i]
		}
		l.gains[i].Store(math.Float64bits(g))
	}
}

func (l *Levels) read(stems int) (cue, song float64, gains []float64) {
	cue, song = math.Float64frombits(l.cue.Load()), math.Float64frombits(l.song.Load())
	gains = make([]float64, stems)
	for i := range gains {
		gains[i] = 1
		if i < len(l.gains) {
			gains[i] = math.Float64frombits(l.gains[i].Load())
		}
	}
	return
}

// Mix is what one playback plays: the song (when Song is set) and the cue track.
type Mix struct {
	PCM     *bass.PCM
	Delay   float64 // song.ini delay: chart time t is audio time t + Delay
	Song    bool
	SongVol float64
	CueVol  float64 // the cues' volume; 0 is full volume
	Track   *cuesynth.CueTrack
	// Metro is the metronome's clicks, mixed with the cues while Levels has the metronome on (always
	// without Levels), so turning it on or off is heard at once.
	Metro *cuesynth.CueTrack
	metro []float32
	// Stems, when set, play in place of PCM, each at its gain.
	Stems []*bass.PCM
	Gains []float64
	// Levels, when set, replace SongVol, CueVol and Gains and are read on each buffer.
	Levels *Levels
	// last is each stem's gain at the end of the last buffer: a change fades in over one buffer, so
	// muting a stem (a miss in play mode) doesn't click.
	last []float64
}

// Source plays the mix from chart time from to to (seconds).
func (m *Mix) Source(from, to float64) bass.Source {
	frame := int(math.Round(from * bass.Rate))
	end := int(math.Round(to * bass.Rate))
	delay := int(math.Round(m.Delay * bass.Rate))
	return func(out []float32) int {
		n := min(len(out)/2, end-frame)
		if n <= 0 {
			return 0
		}
		buf := out[:n*2]
		cueVol, songVol, gains := m.CueVol, m.SongVol, m.Gains
		if m.Levels != nil {
			cueVol, songVol, gains = m.Levels.read(len(m.Stems))
		}
		if m.Track != nil {
			m.Track.RenderInto(buf, frame)
			if m.Metro != nil && (m.Levels == nil || !m.Levels.metroOff.Load()) {
				if cap(m.metro) < len(buf) {
					m.metro = make([]float32, len(buf))
				}
				click := m.metro[:len(buf)]
				m.Metro.RenderInto(click, frame)
				for i, v := range click {
					buf[i] += v
				}
			}
			if cueVol > 0 && cueVol != 1 {
				for i := range buf {
					buf[i] *= float32(cueVol)
				}
			}
		} else {
			for i := range buf {
				buf[i] = 0
			}
		}
		if m.Song && len(m.Stems) > 0 {
			if len(m.last) != len(m.Stems) {
				m.last = make([]float64, len(m.Stems))
				for k := range m.last {
					m.last[k] = -1
				}
			}
			for k, st := range m.Stems {
				g := songVol
				if k < len(gains) {
					g *= gains[k]
				}
				g0 := m.last[k]
				if g0 < 0 {
					g0 = g
				}
				m.last[k] = g
				if st == nil || g == 0 && g0 == 0 {
					continue
				}
				s := st.Samples
				for i := 0; i < n; i++ {
					f := frame + i + delay
					if f < 0 || 2*f+1 >= len(s) {
						continue
					}
					gi := g
					if g0 != g {
						gi = g0 + (g-g0)*float64(i)/float64(n)
					}
					buf[2*i] += float32(float64(s[2*f]) / 32768 * gi)
					buf[2*i+1] += float32(float64(s[2*f+1]) / 32768 * gi)
				}
			}
		} else if m.Song && m.PCM != nil {
			s := m.PCM.Samples
			for i := 0; i < n; i++ {
				f := frame + i + delay
				if f < 0 || 2*f+1 >= len(s) {
					continue
				}
				buf[2*i] += float32(float64(s[2*f]) / 32768 * songVol)
				buf[2*i+1] += float32(float64(s[2*f+1]) / 32768 * songVol)
			}
		}
		frame += n
		return n
	}
}

// Sing is a vocal note at its real pitch (MIDI 36 to 84), a soft steady tone held to end. An
// unpitched note is a breathy hiss around its pitch; percussion (pitch 96) a short knock.
func (v *Voice) Sing(pitch int, at, end float64, unpitched bool) []*cuesynth.Play {
	vol := 0.8 * v.set.Volume("keynote")
	if pitch >= 96 {
		if v.perc == nil {
			v.perc = &cuesynth.Sound{Samples: cuesynth.Tone(1800, 0.06, 0.001, 0.015, 1, 0.6)}
		}
		return []*cuesynth.Play{v.play(at, v.perc, 0, vol)}
	}
	end = math.Max(end, at+0.12)
	if unpitched {
		return []*cuesynth.Play{v.hold(at, v.keys.Hold(pitch), 0, vol, end)}
	}
	if v.sung == nil {
		v.sung = map[int]*cuesynth.Sound{}
	}
	s, ok := v.sung[pitch]
	if !ok {
		s = &cuesynth.Sound{Samples: cuesynth.Loop(cuesynth.MidiToHz(float64(pitch)), 0.5, 0.5)}
		v.sung[pitch] = s
	}
	p := v.hold(at, s, 0, vol, end)
	p.FadeIn = 0.03
	return []*cuesynth.Play{p}
}

// PlayOptions are play mode's settings; zero values are the defaults.
type PlayOptions struct {
	ListenRepeat bool
	CallLength   int   // Listen and Repeat bars: 1, 2 or 4; 0 the default
	CueRepeats   *bool // nil: the default
	LeadMs       int   // Look-ahead for guitar, bass and keys; 0 the default
	DrumLeadMs   int   // Drums Look-ahead; 0 the default
}

// Base is the editor's default settings (a copy).
func (v *Voice) Base() *cuesynth.Settings {
	s := *v.set
	return &s
}

// Settings is the defaults with play mode's options on top (a copy).
func (v *Voice) Settings(o PlayOptions) *cuesynth.Settings { return Apply(v.set, o) }

// Apply is base with play mode's options on top (a copy).
func Apply(base *cuesynth.Settings, o PlayOptions) *cuesynth.Settings {
	s := *base
	s.ListenRepeat = o.ListenRepeat
	if o.CallLength == 1 || o.CallLength == 2 || o.CallLength == 4 {
		s.CallLength = o.CallLength
	}
	if o.CueRepeats != nil {
		s.CueRepeats = *o.CueRepeats
	}
	if o.LeadMs > 0 {
		s.LookAheadMs = o.LeadMs
	}
	if o.DrumLeadMs > 0 {
		s.DrumLookAheadMs = o.DrumLeadMs
	}
	return &s
}

// Played is a part scheduled for play mode.
type Played struct {
	Plays []*cuesynth.Play
	// Kept is the ticks of the notes you play: with Listen and Repeat the notes in the listen bars
	// are taken out, as in the mod. Nil with Play What You Hear (every note is played).
	Kept map[int]bool
	// Groups are Listen and Repeat's calls and answers, in time order; none for Play What You Hear.
	Groups []*cuesynth.Group
	Lead   float64
}

// PlayCues is a part as the game plays it: Play What You Hear (the cues come a look-ahead before
// each note) or Listen and Repeat (each pattern's calls in the bars before it, with the listen and
// your-turn swells), the same scheduling as the song preview and the mod.
func (v *Voice) PlayCues(view *chartfile.Chart, part, diff string, o PlayOptions) Played {
	set := v.Settings(o)
	drums := part == "drums"
	out := Played{Lead: set.Lead(0, drums)}
	var calls *cuesynth.Calls
	keep := func(tick int) {
		if out.Kept == nil {
			out.Kept = map[int]bool{}
		}
		out.Kept[tick] = true
	}
	var bank *cuesynth.Bank
	switch part {
	case "drums":
		notes := view.DrumNotes(diff)
		if len(notes) == 0 {
			return out
		}
		bank = cuesynth.NewBank(9, true, set.Lead(notes[0].Time, drums), true)
		if set.ListenRepeat {
			notes, calls = cuesynth.CutDrums(notes, view.Tempo, set.CallLength)
			for _, n := range notes {
				keep(n.Tick)
			}
		}
		out.Plays = cuesynth.ScheduleDrums(notes, view.DrumMode, set, bank, calls, view.DrumFills(diff), cuesynth.DrumStarSim(notes, view.Tempo))
	case "prokeys":
		notes := view.ProkeysNotes(diff)
		if len(notes) == 0 {
			return out
		}
		bank = cuesynth.NewBank(9, true, set.Lead(notes[0].Time, drums), false)
		if set.ListenRepeat {
			notes, calls = cuesynth.CutKeys(notes, view.Tempo, set.CallLength)
			for _, n := range notes {
				keep(n.Tick)
			}
		}
		out.Plays = cuesynth.ScheduleProkeys(notes, set, bank, cuesynth.NewKeyBank(), calls, cuesynth.KeyStarSim(notes, view.Tempo))
	default:
		notes := view.Notes(part, diff)
		if len(notes) == 0 {
			return out
		}
		bank = cuesynth.NewBank(9, true, set.Lead(notes[0].Time, drums), false)
		if set.ListenRepeat {
			notes, calls = cuesynth.CutNotes(notes, view.Tempo, set.CallLength)
			for _, n := range notes {
				keep(n.Tick)
			}
		}
		out.Plays = cuesynth.Schedule(notes, view.Tempo, set, bank, calls, cuesynth.NoteStarSim(notes, view.Tempo), 0, math.Inf(1))
	}
	if calls != nil {
		out.Plays = append(out.Plays, calls.Swells(set, bank)...)
		out.Groups = calls.Groups
		if out.Kept == nil {
			out.Kept = map[int]bool{}
		}
	}
	if set.Mono {
		for _, p := range out.Plays {
			p.Pan = 0
		}
	}
	return out
}

// Judged is the sound of a hit (a soft click) or a miss (a short low tone), played at once.
func (v *Voice) Judged(hit bool) []*cuesynth.Play {
	if v.judge[0] == nil {
		v.judge[0] = &cuesynth.Sound{Samples: cuesynth.Tone(110, 0.16, 0.002, 0.06, 0.3, 0.5)}
		v.judge[1] = &cuesynth.Sound{Samples: cuesynth.Tone(2400, 0.03, 0.001, 0.008, 0.2, 0.35)}
	}
	if hit {
		return []*cuesynth.Play{v.play(0, v.judge[1], 0, 0.5*v.set.Volume("keynote"))}
	}
	return []*cuesynth.Play{v.play(0, v.judge[0], 0, 0.8*v.set.Volume("keynote"))}
}
