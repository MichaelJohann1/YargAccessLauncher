package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// The stage events list (Control Shift L): camera cuts, lighting, effects and the band's states, in
// song order, in plain words. Drum hit animations and hand positions are counted, not listed.

type stageEvent struct {
	tick  int
	text  string
	track string // where it is: "VENUE", "drums", "vocals" or a five-fret part's key
	raw   string // the text event, without brackets
	notes []int  // or the VENUE notes starting at tick
}

// cameraWho names the players in a camera cut code: g guitarist, b bassist, d drummer, k keyboard
// player, v singer.
var cameraWho = map[string]string{"g": "guitarist", "b": "bassist", "d": "drummer", "k": "keyboard player", "v": "singer",
	"all": "whole band", "front": "front of the band"}

var cameraShot = map[string]string{"near": "close", "far": "far", "behind": "from behind", "closeup": "close-up",
	"closeup_hand": "hand close-up", "closeup_head": "face close-up"}

// cameraText is a [coop_...] cut in words: coop_g_closeup_hand is "guitarist, hand close-up".
func cameraText(code string) string {
	code = strings.TrimPrefix(code, "coop_")
	who, shot, _ := strings.Cut(code, "_")
	var names []string
	if n, ok := cameraWho[who]; ok {
		names = []string{n}
	} else {
		for _, c := range who {
			if n, ok := cameraWho[string(c)]; ok {
				names = append(names, n)
			}
		}
	}
	if len(names) == 0 {
		return "Camera: " + strings.ReplaceAll(code, "_", " ")
	}
	s := cameraShot[shot]
	if s == "" {
		s = strings.ReplaceAll(shot, "_", " ")
	}
	return "Camera: " + strings.Join(names, " and ") + ", " + s
}

var directedText = map[string]string{
	"guitar": "guitar solo shot", "bass": "bass solo shot", "drums": "drum solo shot", "vocals": "singer shot",
	"all": "whole band shot", "stagedive": "stage dive", "crowdsurf": "crowd surf", "bre": "big rock ending",
	"brej": "big rock ending jump", "guitar_cam": "guitarist into the camera", "bass_cam": "bassist into the camera",
	"vocals_cam": "singer into the camera", "all_cam": "band into the camera", "drums_kd": "drummer's kick drum",
	"drums_lt": "drummer, low shot", "drums_np": "drummer, no player", "crowd_g": "guitarist and the crowd",
	"crowd_b": "bassist and the crowd", "crowd_pnt": "drummer pointing", "drums_pnt": "drummer pointing",
	"duo_drums": "singer and drummer", "duo_guitar": "singer and guitarist", "duo_bass": "singer and bassist",
	"duo_gb": "guitarist and bassist", "duo_kv": "singer and keyboard player", "duo_kg": "guitarist and keyboard player",
	"duo_kb": "bassist and keyboard player", "guitar_cls": "guitarist close", "bass_cls": "bassist close",
	"vocals_cls": "singer close", "all_lt": "whole band, low shot", "all_yeah": "whole band cheering",
	"guitar_np": "guitarist, no player", "bass_np": "bassist, no player", "vocals_np": "singer, no player",
}

// lightingText is a [lighting (name)] event in words.
func lightingText(t string) string {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(t, "lighting")), "("), ")"))
	words := map[string]string{"": "default", "bre": "big rock ending", "loop_warm": "warm", "loop_cool": "cool",
		"manual_warm": "warm, held", "manual_cool": "cool, held", "blackout_spot": "blackout with spotlights",
		"silhouettes_spot": "silhouettes with spotlights", "dischord": "discord"}
	if w, ok := words[name]; ok {
		return "Lighting: " + w
	}
	return "Lighting: " + strings.ReplaceAll(name, "_", " ")
}

// venueNoteText is a VENUE note in words (YARG.Core MidIOHelper's VENUE_NOTE_LOOKUP).
var venueNoteText = map[int]string{
	37: "Spotlight on the bassist", 38: "Spotlight on the drummer", 39: "Spotlight on the guitarist",
	40: "Spotlight on the singer", 41: "Spotlight on the keyboard player",
	48: "Lighting: next step", 49: "Lighting: previous step", 50: "Lighting: first step",
	60: "Camera: random", 61: "Camera: bassist", 62: "Camera: drummer", 63: "Camera: guitarist", 64: "Camera: singer",
	85: "Bassist sings along", 86: "Drummer sings along", 87: "Guitarist sings along",
	96: "Effect: normal", 97: "Effect: black and white", 98: "Effect: grainy film", 99: "Effect: sepia",
	100: "Effect: silver", 101: "Effect: negative", 102: "Effect: choppy black and white", 103: "Effect: bloom",
	104: "Effect: red, the rest grey", 105: "Effect: mirror", 106: "Effect: blue scan lines", 107: "Effect: scan lines",
	108: "Effect: black and white scan lines", 109: "Effect: security camera", 110: "Effect: long trails",
}

// ppText is the post-processing effects named in .pp events (YARG.Core VENUE_TEXT_CONVERSION_LOOKUP).
var ppText = map[string]string{
	"bloom": "bloom", "bright": "bright", "clean_trails": "trails", "contrast_a": "black and white, high contrast",
	"desat_blue": "blue, the rest grey", "desat_posterize_trails": "grey trails", "film_contrast": "high contrast",
	"film_b+w": "black and white", "film_sepia_ink": "sepia", "film_silvertone": "silver",
	"film_contrast_red": "red contrast", "film_contrast_green": "green contrast", "film_contrast_blue": "blue contrast",
	"film_16mm": "grainy film", "film_blue_filter": "blue scan lines", "flicker_trails": "flickering trails",
	"horror_movie_special": "red and black negative", "photocopy": "choppy black and white",
	"photo_negative": "negative", "posterize": "posterized", "profilm_a": "normal", "profilm_b": "red, the rest grey",
	"profilm_mirror_a": "mirror", "profilm_psychedelic_blue_red": "red and blue", "shitty_tv": "bad TV",
	"space_woosh": "space trails", "video_a": "scan lines", "video_bw": "black and white scan lines",
	"video_security": "security camera", "video_trails": "long trails",
}

// venueText is a VENUE text event in words, or "" for one it doesn't describe. Older charts write
// directed cuts as "do_directed_cut directed_guitar"; YARG finds the cut anywhere in the text.
func venueText(t string) string {
	t = strings.TrimSpace(strings.TrimPrefix(t, "optional "))
	if i := strings.Index(t, "directed_"); i > 0 {
		t = t[i:]
	}
	if i := strings.Index(t, "coop_"); i > 0 {
		t = t[i:]
	}
	switch t {
	case "verse", "chorus":
		return "Lighting: " + t
	case "FogOn":
		return "Fog on"
	case "FogOff":
		return "Fog off"
	}
	if strings.HasSuffix(t, ".pp") {
		if w, ok := ppText[strings.ToLower(strings.TrimSuffix(t, ".pp"))]; ok {
			return "Effect: " + w
		}
	}
	switch {
	case strings.HasPrefix(t, "coop_"):
		return cameraText(t)
	case strings.HasPrefix(t, "directed_"):
		d := strings.TrimPrefix(t, "directed_")
		if w, ok := directedText[d]; ok {
			return "Camera: " + w
		}
		return "Camera: " + strings.ReplaceAll(d, "_", " ")
	case strings.HasPrefix(t, "lighting"):
		return lightingText(t)
	case strings.HasPrefix(t, "bonusfx"):
		return "Stage effect: bonus effect"
	case t == "fog_on", t == "fog_off":
		return "Fog " + strings.TrimPrefix(t, "fog_")
	case strings.HasSuffix(t, ".pp"):
		return "Effect: " + strings.TrimSuffix(t, ".pp")
	case t == "first", t == "next", t == "prev":
		return "Lighting: " + map[string]string{"first": "first step", "next": "next step", "prev": "previous step"}[t]
	}
	return ""
}

var stateText = map[string]string{"idle": "rests", "idle_realtime": "rests", "idle_intense": "rests, excited",
	"play": "plays", "play_solo": "plays a solo", "intense": "plays hard", "mellow": "plays softly"}

// stageEvents is every stage event in the song, and counts of the drum and hand animations.
func (e *Editor) stageEvents() (out []stageEvent, drumAnims, handAnims int) {
	s := e.Song
	addStates := func(who, track string, evs []song.Event) {
		for _, ev := range evs {
			if !ev.IsText() {
				continue
			}
			t := ev.Text()
			if w, ok := stateText[t]; ok {
				out = append(out, stageEvent{tick: ev.Tick, text: who + " " + w, track: track, raw: t})
			} else if strings.HasPrefix(t, "map HandMap_") || strings.HasPrefix(t, "map StrumMap_") {
				out = append(out, stageEvent{tick: ev.Tick, text: who + ": " + handMapText(t), track: track, raw: t})
			}
		}
	}
	who := map[string]string{"guitar": "Guitarist", "guitarcoop": "Co-op guitarist", "rhythm": "Rhythm guitarist",
		"bass": "Bassist", "keys": "Keyboard player"}
	for _, f := range song.FiveFretTracks {
		if t := s.Five[f.Key]; t != nil {
			addStates(who[f.Key], f.Key, t.Events)
			for _, sp := range t.Spans {
				if sp.Note >= 40 && sp.Note <= 59 {
					handAnims++
				}
			}
		}
	}
	if t := s.Drums; t != nil {
		addStates("Drummer", "drums", t.Events)
		for _, sp := range t.Spans {
			if sp.Note >= 24 && sp.Note <= 51 {
				drumAnims++
			}
		}
	}
	if t := s.Vocals["vocals"]; t != nil {
		addStates("Singer", "vocals", t.Events)
	}
	for _, o := range s.Other {
		if o.Name != "VENUE" {
			continue
		}
		spans, evs := song.TrackSpans(o)
		// Camera notes at one moment are one cut that picks among the players marked (60 random,
		// 61-64 players), with limits on the shot (70-73).
		who := map[int][]string{}
		limits := map[int][]string{}
		cutNotes := map[int][]int{}
		var cutTicks []int
		for _, sp := range spans {
			switch {
			case sp.Note >= 60 && sp.Note <= 64:
				cutNotes[sp.Start] = append(cutNotes[sp.Start], sp.Note)
				if len(who[sp.Start]) == 0 {
					cutTicks = append(cutTicks, sp.Start)
				}
				who[sp.Start] = append(who[sp.Start], []string{"anyone", "bassist", "drummer", "guitarist", "singer"}[sp.Note-60])
			case sp.Note >= 70 && sp.Note <= 73:
				cutNotes[sp.Start] = append(cutNotes[sp.Start], sp.Note)
				limits[sp.Start] = append(limits[sp.Start], []string{"not from behind", "only far", "only close", "not close"}[sp.Note-70])
			default:
				if w, ok := venueNoteText[sp.Note]; ok {
					out = append(out, stageEvent{tick: sp.Start, text: w, track: "VENUE", notes: []int{sp.Note}})
				}
			}
		}
		for _, tk := range cutTicks {
			names := who[tk]
			if len(names) > 1 {
				var keep []string
				for _, n := range names {
					if n != "anyone" {
						keep = append(keep, n)
					}
				}
				names = keep
			}
			text := "Camera: " + orWords(names)
			if l := limits[tk]; len(l) > 0 {
				text += ", " + strings.Join(l, ", ")
			}
			out = append(out, stageEvent{tick: tk, text: text, track: "VENUE", notes: cutNotes[tk]})
		}
		for _, ev := range evs {
			if ev.IsText() {
				if w := venueText(ev.Text()); w != "" {
					out = append(out, stageEvent{tick: ev.Tick, text: w, track: "VENUE", raw: ev.Text()})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].tick < out[j].tick })
	return out, drumAnims, handAnims
}

// stageList lists the stage events; Enter on one moves there.
func (e *Editor) stageList() {
	evs, drums, hands := e.stageEvents()
	var extra []string
	if drums > 0 {
		extra = append(extra, fmt.Sprintf("%d drum hit animations", drums))
	}
	if hands > 0 {
		extra = append(extra, fmt.Sprintf("%d guitar and bass hand positions", hands))
	}
	if len(evs) == 0 {
		if len(extra) > 0 {
			e.say("No camera, lighting or band events; the chart has " + joinWords(extra))
			return
		}
		e.say("No camera, lighting or band events in this chart. Control Shift A adds them")
		return
	}
	keep := e.lastBar
	var items []string
	for _, ev := range evs {
		items = append(items, capitalize(e.positionText(ev.tick, true))+": "+ev.text)
	}
	e.lastBar = keep
	prompt := fmt.Sprintf("%d events", len(evs))
	if len(extra) > 0 {
		prompt += ", and " + joinWords(extra) + " (not listed)"
	}
	i := e.host.Choose("Stage events", prompt+". Enter goes there:", items)
	if i < 0 || i >= len(evs) {
		return
	}
	e.lastBar = -1
	e.moveTo(evs[i].tick, evs[i].text)
	e.markKind, e.markTick = "stage", evs[i].tick
}

// orWords is "a", "a or b", "a, b or c".
func orWords(w []string) string {
	switch len(w) {
	case 0:
		return ""
	case 1:
		return w[0]
	}
	return strings.Join(w[:len(w)-1], ", ") + " or " + w[len(w)-1]
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// handMapText is a [map HandMap_...] or [map StrumMap_...] event in words: how the character's left
// hand (fretting) or right hand (strumming) is animated. Only seen in the game.
func handMapText(t string) string {
	words := map[string]string{
		"HandMap_Default":   "fretting hand normal",
		"HandMap_NoChords":  "fretting hand plays single notes, no chord shapes",
		"HandMap_AllChords": "fretting hand makes a chord shape on every note",
		"HandMap_Solo":      "fretting hand plays a solo",
		"HandMap_DropD":     "fretting hand in drop D: power chords with one finger across the low strings",
		"HandMap_DropD2":    "fretting hand in drop D, with the low string open",
		"HandMap_AllBend":   "fretting hand bends every note",
		"HandMap_Chord_C":   "fretting hand holds a C chord shape",
		"HandMap_Chord_D":   "fretting hand holds a D chord shape",
		"HandMap_Chord_A":   "fretting hand holds an A chord shape",
		"StrumMap_Default":  "strumming hand normal",
		"StrumMap_Pick":     "strumming hand uses a pick",
		"StrumMap_SlapBass": "strumming hand slaps the bass",
	}
	name := strings.TrimPrefix(t, "map ")
	if w, ok := words[name]; ok {
		return w
	}
	if strings.HasPrefix(name, "StrumMap_") {
		return "strumming hand " + strings.ReplaceAll(strings.TrimPrefix(name, "StrumMap_"), "_", " ")
	}
	return "fretting hand " + strings.ReplaceAll(strings.TrimPrefix(name, "HandMap_"), "_", " ")
}
