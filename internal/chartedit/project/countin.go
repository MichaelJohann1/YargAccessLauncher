package project

import (
	"encoding/binary"
	"math"
)

// click is a short woodblock-like tap at frame at; accent is higher and louder, for a bar's first beat.
func click(out []int16, at int, accent bool, rate int) {
	freq, gain := 1000.0, 0.45
	if accent {
		freq, gain = 1500, 0.6
	}
	n := rate * 6 / 100
	for i := 0; i < n && (at+i)*2+1 < len(out); i++ {
		t := float64(i) / float64(rate)
		v := gain * math.Exp(-t/0.012) * math.Sin(2*math.Pi*freq*t) * 32767
		for c := range 2 {
			j := (at+i)*2 + c
			out[j] = int16(math.Max(-32768, math.Min(32767, float64(out[j])+v)))
		}
	}
}

// wavFile is interleaved 16-bit stereo samples as a WAV file.
func wavFile(samples []int16, rate int) []byte {
	n := len(samples)
	b := make([]byte, 44+n*2)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n*2))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n*2))
	for i, v := range samples {
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(v))
	}
	return b
}
