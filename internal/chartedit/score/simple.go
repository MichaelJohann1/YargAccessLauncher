package score

import (
	"math"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// The built-in sounds play a score when the downloaded instrument sounds are not wanted. They are
// made here from sine waves and noise: a piano, a soft sung "oo", plucked guitars (nylon, steel,
// clean electric, muted, overdriven and distorted) and basses, a held tone for every other
// instrument and a small drum kit. Plainer than the downloaded sounds, but nothing to download.

const tableSize = 2048

// table is one period of a wave built from harmonics with the given weights (index 0 is the fundamental).
func table(weights []float64) []float32 {
	t := make([]float32, tableSize)
	for i := range t {
		x := 2 * math.Pi * float64(i) / tableSize
		v := 0.0
		for k, w := range weights {
			if w != 0 {
				v += w * math.Sin(float64(k+1)*x)
			}
		}
		t[i] = float32(v)
	}
	return t
}

// harmonics are weights 1/k^slope up to n harmonics, cut off below 10 kHz for the given pitch.
func harmonics(freq float64, n int, slope float64) []float64 {
	w := make([]float64, 0, n)
	for k := 1; k <= n && float64(k)*freq < 10000; k++ {
		w = append(w, 1/math.Pow(float64(k), slope))
	}
	return w
}

// choirWeights are the harmonics of a soft hummed "oo": the note itself is always the loudest part,
// with a little warmth around 450 Hz and almost nothing above 1.5 kHz, so no overtone stands out and
// makes it sound sharp or harsh.
func choirWeights(freq float64) []float64 {
	var w []float64
	for k := 1; float64(k)*freq < 3000; k++ {
		f := float64(k) * freq
		d := (f - 450) / 250
		v := 1/float64(k*k) + 0.2*math.Exp(-d*d)
		v /= 1 + math.Pow(f/1400, 4)
		w = append(w, v)
	}
	return w
}

func pitchHz(p int) float64 { return 440 * math.Pow(2, float64(p-69)/12) }

// renderSimple plays lines on the built-in sounds and returns a WAV file like Render.
func renderSimple(tm *chartfile.TempoMap, lines []Line, seconds float64) []byte {
	total := int(seconds * SampleRate)
	buf := make([]float32, total)
	noise := newNoise()
	for _, l := range lines {
		for _, n := range l.Notes {
			on := int(tm.Time(n.Tick) * SampleRate)
			off := max(on+1, int(tm.Time(n.Tick+n.Len)*SampleRate))
			if on >= total {
				continue
			}
			vel := float32(n.Vel)
			if vel <= 0 {
				vel = 90
			}
			gain := min(vel, 127) / 127
			switch {
			case l.Drums:
				drum(buf[on:], n.Pitch, gain, noise)
			case l.Program >= 52 && l.Program <= 54:
				choir(buf[on:], n.Pitch, off-on, gain)
			case l.Program >= 0 && l.Program <= 7:
				piano(buf[on:], n.Pitch, off-on, gain)
			case l.Program >= 24 && l.Program <= 39:
				pluck(buf[on:], n.Pitch, off-on, gain, plucks[l.Program-24], noise)
			default:
				held(buf[on:], n.Pitch, off-on, gain)
			}
		}
	}
	peak := float32(0)
	for _, v := range buf {
		peak = max(peak, abs32(v))
	}
	gain := float32(1)
	if peak > 0 {
		gain = 0.8 / peak
	}
	return wav(buf, buf, gain)
}

// piano is a struck string: a bright part that fades fast over a mellow part that rings, faster for high notes.
func piano(out []float32, pitch, held int, gain float32) {
	f := pitchHz(pitch)
	bright := table(harmonics(f, 12, 1.2))
	mellow := table(harmonics(f, 3, 2))
	fast := 3 + f/200
	slow := 0.6 + f/900
	release := held + SampleRate*3/10
	step := f * tableSize / SampleRate
	phase := 0.0
	for i := 0; i < len(out) && i < held+SampleRate*4 && i < release; i++ {
		t := float64(i) / SampleRate
		env := 0.6*math.Exp(-t*fast) + 0.4*math.Exp(-t*slow)
		if i < 130 {
			env *= float64(i) / 130
		}
		if i > held {
			env *= math.Exp(-float64(i-held) / SampleRate * 14)
		}
		if i > held && env < 0.0005 {
			break
		}
		j := int(phase) & (tableSize - 1)
		b := math.Exp(-t * fast * 1.5)
		out[i] += gain * float32(env) * (float32(b)*bright[j] + float32(1-b)*mellow[j]) * 0.4
		phase += step
	}
}

// choir is a soft sung "oo": three voices a little out of tune with each other swell in, waver
// once the note has settled and fade out after it.
func choir(out []float32, pitch, held int, gain float32) {
	f := pitchHz(pitch)
	wave := table(choirWeights(f))
	scale := float32(0)
	for _, v := range wave {
		scale = max(scale, abs32(v))
	}
	if scale > 0 {
		scale = 1 / scale
	}
	detune := [3]float64{math.Pow(2, -7.0/1200), 1, math.Pow(2, 7.0/1200)}
	var phase [3]float64
	phase[1], phase[2] = tableSize/3, tableSize*2/3
	end := held + SampleRate/4
	for i := 0; i < len(out) && i < end; i++ {
		t := float64(i) / SampleRate
		env := min(1, t/0.12)
		env *= env
		if i > held {
			env *= 1 - float64(i-held)/float64(end-held)
		}
		v := float32(0)
		for k := range phase {
			vib := 1 + 0.0035*math.Sin(2*math.Pi*(5+0.3*float64(k))*t+float64(k))*min(1, max(0, t-0.25)/0.4)
			v += wave[int(phase[k])&(tableSize-1)]
			phase[k] += f * detune[k] * vib * tableSize / SampleRate
		}
		out[i] += gain * float32(env) * v * scale * 0.12
	}
}

// held is a plain tone for every other instrument: quick to start, steady while held, short to stop.
func held(out []float32, pitch, held int, gain float32) {
	f := pitchHz(pitch)
	wave := table(harmonics(f, 8, 1.4))
	end := held + SampleRate/10
	step := f * tableSize / SampleRate
	phase := 0.0
	for i := 0; i < len(out) && i < end; i++ {
		t := float64(i) / SampleRate
		env := min(1, t/0.02) * (0.7 + 0.3*math.Exp(-t*2))
		if i > held {
			env *= 1 - float64(i-held)/float64(end-held)
		}
		j := int(phase) & (tableSize - 1)
		out[i] += gain * float32(env) * wave[j] * 0.3
		phase += step
	}
}

// pluckSound is how one guitar or bass sounds: bright is how sharp the pick is (0 to 1), ring how
// many seconds a held note takes to die away, drive how hard it is distorted (0 for clean).
type pluckSound struct{ bright, ring, drive, level float64 }

// plucks are General MIDI programs 24 to 39: eight guitars, then eight basses.
var plucks = [16]pluckSound{
	{0.3, 2.5, 0, 1},    // nylon
	{0.7, 3, 0, 0.9},    // steel
	{0.3, 2, 0, 1},      // jazz
	{0.55, 3, 0, 0.9},   // clean electric
	{0.4, 0.2, 0, 1},    // muted
	{0.6, 5, 4, 0.5},    // overdriven
	{0.6, 6, 12, 0.45},  // distorted
	{0.55, 3, 0, 0.9},   // harmonics, played as clean
	{0.2, 1.5, 0, 1.3},  // acoustic bass
	{0.25, 3, 0, 1.3},   // finger bass
	{0.5, 3, 0, 1.2},    // pick bass
	{0.18, 3.5, 0, 1.3}, // fretless
	{0.85, 2, 0, 1.1},   // slap
	{0.85, 2, 0, 1.1},   // slap 2
	{0.6, 1, 1.5, 1},    // synth bass
	{0.6, 1, 1.5, 1},    // synth bass 2
}

// pluck is a plucked string: a short burst of noise goes round a loop one period long, losing a
// little of its top each time, so it starts bright and mellows as it rings. Letting go damps it.
func pluck(out []float32, pitch, held int, gain float32, ps pluckSound, noise *noiseGen) {
	f := pitchHz(pitch)
	period := SampleRate / f
	n := min(len(out), held+SampleRate*15/100, int((ps.ring+0.2)*SampleRate))
	if n <= 0 {
		return
	}
	s := make([]float64, n)
	// The burst: noise smoothed by how bright the pick is, with its average taken out.
	p := min(n, int(period)+1)
	lp, mean := 0.0, 0.0
	for i := 0; i < p; i++ {
		lp += ps.bright * (float64(noise.next()) - lp)
		s[i] = lp
		mean += lp
	}
	mean /= float64(p)
	peak := 0.0
	for i := 0; i < p; i++ {
		s[i] -= mean
		peak = max(peak, math.Abs(s[i]))
	}
	if peak > 0 {
		for i := 0; i < p; i++ {
			s[i] /= peak
		}
	}
	ringLoss := math.Pow(10, -3*period/(ps.ring*SampleRate))
	offLoss := math.Pow(10, -3*period/(0.08*SampleRate))
	delay := period - 0.5 // the averaging below adds half a sample
	read := func(x float64) float64 {
		if x < 0 {
			return 0
		}
		k := int(x)
		fr := x - float64(k)
		a := s[k]
		b := 0.0
		if k+1 < len(s) {
			b = s[k+1]
		}
		return a + (b-a)*fr
	}
	for i := 0; i < n; i++ {
		x := float64(i) - delay
		if x < 0 {
			continue
		}
		loss := ringLoss
		if i > held {
			loss = offLoss
		}
		s[i] += loss * 0.5 * (read(x) + read(x-1))
	}
	tone := 0.0
	for i := 0; i < n; i++ {
		v := s[i]
		if ps.drive > 0 {
			v = math.Tanh(ps.drive*v) / math.Tanh(ps.drive)
			tone += 0.35 * (v - tone) // takes the fizz off, like a speaker
			v = tone
		}
		if i < 20 {
			v *= float64(i) / 20
		}
		out[i] += gain * float32(v*0.3*ps.level)
	}
}

// drum plays General MIDI drum notes: kick, snare, hi-hats, cymbals and toms.
func drum(out []float32, pitch int, gain float32, noise *noiseGen) {
	switch pitch {
	case 35, 36: // kick: a sine that drops from 120 Hz to 50 Hz
		sweep(out, 120, 50, 0.35, gain*1.2)
	case 37, 38, 39, 40: // snare: a short tone with noise
		sweep(out, 200, 160, 0.12, gain*0.5)
		hiss(out, 0.18, gain*0.6, false, noise)
	case 42, 44: // closed and pedal hi-hat
		hiss(out, 0.05, gain*0.35, true, noise)
	case 46: // open hi-hat
		hiss(out, 0.35, gain*0.35, true, noise)
	case 49, 52, 55, 57: // crash
		hiss(out, 1.4, gain*0.4, true, noise)
	case 51, 53, 59: // ride
		hiss(out, 0.6, gain*0.25, true, noise)
		sweep(out, 2500, 2500, 0.5, gain*0.05)
	default: // toms and the rest: a sine that drops, higher notes higher
		f := 60 + float64(max(0, pitch-40))*12
		sweep(out, f*1.5, f, 0.3, gain*0.8)
	}
}

// sweep is a sine sliding from one frequency to another while it fades over the given seconds.
func sweep(out []float32, from, to, secs float64, gain float32) {
	n := int(secs * SampleRate)
	phase := 0.0
	for i := 0; i < len(out) && i < n; i++ {
		t := float64(i) / SampleRate
		f := to + (from-to)*math.Exp(-t*25)
		out[i] += gain * float32(math.Exp(-t*5/secs)*math.Sin(phase))
		phase += 2 * math.Pi * f / SampleRate
	}
}

// hiss is noise fading over the given seconds; bright keeps only its high part, for cymbals.
func hiss(out []float32, secs float64, gain float32, bright bool, noise *noiseGen) {
	n := int(secs * SampleRate)
	prev := float32(0)
	for i := 0; i < len(out) && i < n; i++ {
		t := float64(i) / SampleRate
		v := noise.next()
		if bright {
			v, prev = v-prev, v
		}
		out[i] += gain * float32(math.Exp(-t*5/secs)) * v
	}
}

// noiseGen is white noise that comes out the same every time, so an import is repeatable.
type noiseGen struct{ s uint32 }

func newNoise() *noiseGen { return &noiseGen{0x9E3779B9} }

func (g *noiseGen) next() float32 {
	g.s ^= g.s << 13
	g.s ^= g.s >> 17
	g.s ^= g.s << 5
	return float32(int32(g.s)) / float32(1<<31)
}
