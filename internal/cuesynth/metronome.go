package cuesynth

// Metronome is the chart editor's beat sounds: the woodblock metronome the mod had until 0.1.10
// (CueBank.Woodblock, Beat 700 Hz, Measure 1050 Hz and louder). Only the chart editor uses it; the
// song preview and its Bank have no beat ticks.
type Metronome struct {
	Beat, Measure *Sound
}

// NewMetronome builds the two woodblocks.
func NewMetronome() *Metronome {
	return &Metronome{Beat: snd(woodblock(700, 0.55, 63)), Measure: snd(woodblock(1050, 0.8, 64))}
}

// woodblock is CueBank.Woodblock: the block's main mode, a weaker inharmonic one 2.7 times up, both
// dying in under 25 ms, and a burst of noise for the strike.
func woodblock(f, peak float64, seed int64) []float64 {
	body := Overlay(Tone(f, 0.08, 0.0002, 0.018, 0, 0.8), Tone(f*2.7, 0.05, 0.0002, 0.008, 0, 0.35), 0)
	return Level(Overlay(body, Noise(f*2.2, 0.012, 0.0001, 0.003, 0.5, seed), 0), peak)
}
