package edit

import (
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Control Shift A: fill in the stage events from the notes, or add one at the cursor from YARG's
// list (YARG.Core VenueLookup). Playback speaks them as they pass; the stage list turns that off.

// stageChoice is one event the user can add: the words said and the event written.
type stageChoice struct {
	words string
	text  string // a text event, without brackets
	note  int    // or a VENUE note held for a measure (spotlight, singalong)
}

var lightingNames = []string{"verse", "chorus", "intro", "loop_warm", "loop_cool", "manual_warm", "manual_cool",
	"stomp", "dischord", "harmony", "frenzy", "sweep", "searchlights", "silhouettes", "silhouettes_spot",
	"strobe_fast", "strobe_slow", "flare_fast", "flare_slow", "blackout_fast", "blackout_slow", "blackout_spot", "bre"}

var cameraCodes = []string{"all_far", "all_near", "all_behind", "front_near", "front_behind",
	"g_near", "g_behind", "g_closeup_hand", "g_closeup_head", "b_near", "b_behind", "b_closeup_hand", "b_closeup_head",
	"d_near", "d_behind", "d_closeup_hand", "d_closeup_head", "v_near", "v_behind", "v_closeup",
	"k_near", "k_behind", "k_closeup_hand", "k_closeup_head",
	"gv_near", "gv_behind", "bv_near", "bv_behind", "dv_near", "kv_near", "kv_behind", "bg_near", "bg_behind",
	"dg_near", "bd_near", "gk_near", "gk_behind", "bk_near", "bk_behind"}

var directedCodes = []string{"guitar", "bass", "drums", "vocals", "all", "guitar_cls", "bass_cls", "vocals_cls",
	"guitar_cam", "bass_cam", "vocals_cam", "all_cam", "all_lt", "all_yeah", "drums_kd", "drums_lt", "drums_pnt",
	"crowd_g", "crowd_b", "duo_drums", "stagedive", "crowdsurf", "bre", "brej", "guitar_np", "bass_np", "vocals_np", "drums_np"}

var ppNames = []string{"profilm_a", "bloom", "bright", "film_contrast", "contrast_a", "film_b+w", "film_sepia_ink",
	"film_silvertone", "film_16mm", "photo_negative", "photocopy", "posterize", "profilm_mirror_a", "profilm_b",
	"desat_blue", "film_contrast_red", "film_contrast_green", "film_contrast_blue", "profilm_psychedelic_blue_red",
	"horror_movie_special", "shitty_tv", "video_a", "video_bw", "video_security", "film_blue_filter",
	"clean_trails", "video_trails", "flicker_trails", "desat_posterize_trails", "space_woosh"}

// stageMenu lists what can be added; the words are what the list says.
func stageMenu() (names []string, lists [][]stageChoice) {
	add := func(name string, l []stageChoice) {
		names, lists = append(names, name), append(lists, l)
	}
	var cams []stageChoice
	for _, c := range cameraCodes {
		cams = append(cams, stageChoice{words: strings.TrimPrefix(cameraText("coop_"+c), "Camera: "), text: "coop_" + c})
	}
	add("Camera cut", cams)
	var dir []stageChoice
	for _, d := range directedCodes {
		dir = append(dir, stageChoice{words: directedText[d], text: "directed_" + d})
	}
	add("Camera, special shot", dir)
	var lights []stageChoice
	for _, l := range lightingNames {
		lights = append(lights, stageChoice{words: strings.TrimPrefix(lightingText("lighting ("+l+")"), "Lighting: "), text: "lighting (" + l + ")"})
	}
	lights = append(lights, stageChoice{words: "next step", text: "next"}, stageChoice{words: "previous step", text: "prev"},
		stageChoice{words: "first step", text: "first"})
	add("Lighting", lights)
	var fx []stageChoice
	for _, p := range ppNames {
		fx = append(fx, stageChoice{words: ppText[p], text: p + ".pp"})
	}
	fx = append(fx, stageChoice{words: "fog on", text: "FogOn"}, stageChoice{words: "fog off", text: "FogOff"},
		stageChoice{words: "bonus effect", text: "bonusfx"})
	add("Effect", fx)
	var spots []stageChoice
	for n := 37; n <= 41; n++ {
		spots = append(spots, stageChoice{words: strings.TrimPrefix(venueNoteText[n], "Spotlight on the ") + ", for one measure", note: n})
	}
	add("Spotlight", spots)
	var sing []stageChoice
	for n := 85; n <= 87; n++ {
		sing = append(sing, stageChoice{words: strings.TrimSuffix(venueNoteText[n], " sings along") + ", for one measure", note: n})
	}
	add("Singalong", sing)
	return
}

// bandStates is what a band member can do, in list order.
var bandStates = []string{"play", "idle", "play_solo", "intense", "mellow", "idle_intense"}

// stageAdd is Control Shift A: fill in from the notes, or add one event at the cursor.
func (e *Editor) stageAdd() {
	names, lists := stageMenu()
	items := append([]string{"Fill in from the notes"}, names...)
	items = append(items, "Band member")
	i := e.host.Choose("Stage events", "Add at "+e.positionText(e.cursor, true)+", or fill in the whole song:", items)
	switch {
	case i < 0:
		return
	case i == 0:
		e.generateVenue()
		return
	case i == len(items)-1:
		e.addBandState()
		return
	}
	list := lists[i-1]
	words := make([]string, len(list))
	for k, c := range list {
		words[k] = capitalize(c.words)
	}
	k := e.host.Choose(names[i-1], names[i-1]+":", words)
	if k < 0 {
		return
	}
	c := list[k]
	tick := e.cursor
	e.change("stage event", func() {
		idx := -1
		for n, o := range e.Song.Other {
			if o.Name == "VENUE" {
				idx = n
			}
		}
		var spans []song.Span
		var evs []song.Event
		if idx >= 0 {
			spans, evs = song.TrackSpans(e.Song.Other[idx])
		}
		if c.note > 0 {
			b := e.bars[barAt(e.bars, tick)]
			spans = append(spans, song.Span{Start: tick, End: tick + b.Len, Note: c.note, Vel: 100})
		} else {
			evs = append(evs, song.TextEvent(tick, "["+c.text+"]"))
		}
		tr := song.BuildTrack("VENUE", spans, evs)
		if idx >= 0 {
			e.Song.Other[idx] = tr
		} else {
			e.Song.Other = append(e.Song.Other, tr)
		}
	})
	e.say("Added " + names[i-1] + ": " + c.words)
}

// bandTrack is each band member's part track, for the states.
func (e *Editor) bandTracks() (who []string, evs []*[]song.Event) {
	s := e.Song
	for _, p := range []struct{ key, name string }{{"guitar", "Guitarist"}, {"rhythm", "Rhythm guitarist"},
		{"bass", "Bassist"}, {"keys", "Keyboard player"}, {"guitarcoop", "Co-op guitarist"}} {
		if t := s.Five[p.key]; t != nil {
			who, evs = append(who, p.name), append(evs, &t.Events)
		}
	}
	if s.Drums != nil {
		who, evs = append(who, "Drummer"), append(evs, &s.Drums.Events)
	}
	if t := s.Vocals["vocals"]; t != nil {
		who, evs = append(who, "Singer"), append(evs, &t.Events)
	}
	return
}

func (e *Editor) addBandState() {
	who, evs := e.bandTracks()
	if len(who) == 0 {
		e.say("No parts yet: chart a part first")
		return
	}
	p := e.host.Choose("Band member", "Who:", who)
	if p < 0 {
		return
	}
	words := make([]string, len(bandStates))
	for k, s := range bandStates {
		words[k] = capitalize(stateText[s])
	}
	k := e.host.Choose(who[p], who[p]+":", words)
	if k < 0 {
		return
	}
	tick := e.cursor
	e.change("band member", func() {
		*evs[p] = append(*evs[p], song.TextEvent(tick, "["+bandStates[k]+"]"))
		sort.SliceStable(*evs[p], func(a, b int) bool { return (*evs[p])[a].Tick < (*evs[p])[b].Tick })
	})
	e.say("Added: " + who[p] + " " + stateText[bandStates[k]])
}

// --- speaking stage events while playing ---

type stageCue struct {
	time float64
	text string
}

// stageQueue gets the stage events after from, for playback to speak.
func (e *Editor) stageQueue(from float64) {
	e.stageCues, e.stageNext, e.stageLast = nil, 0, from
	if project.ReadPrefs().QuietStage {
		return
	}
	evs, _, _ := e.stageEvents()
	for _, ev := range evs {
		e.stageCues = append(e.stageCues, stageCue{e.tmap.Time(ev.tick), ev.text})
	}
	e.stageNext = sort.Search(len(e.stageCues), func(i int) bool { return e.stageCues[i].time >= from-0.001 })
}

// stageTick says the stage events playback has reached; events at one moment are said together.
func (e *Editor) stageTick() {
	if len(e.stageCues) == 0 || e.pm != nil {
		return
	}
	t := e.host.Position()
	if t < e.stageLast-0.2 { // a loop went back
		e.stageNext = sort.Search(len(e.stageCues), func(i int) bool { return e.stageCues[i].time >= t-0.001 })
	}
	e.stageLast = t
	var said []string
	for e.stageNext < len(e.stageCues) && e.stageCues[e.stageNext].time <= t {
		said = append(said, e.stageCues[e.stageNext].text)
		e.stageNext++
	}
	if len(said) > 0 {
		e.say(strings.Join(said, ". "))
	}
}
