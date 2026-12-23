package bass

// The chart editor's audio: the song decoded once into memory (so the editor can start anywhere at
// once and mix the song with its own sounds), and one output stream whose samples come from a Go
// function, played through YARG's bass_fx.dll so the editor can slow it down without changing pitch.

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	bassStreamDecode = 0x200000
	bassMixerEnd     = 0x10000
	bassFXFreeSource = 0x10000
	bassAttribTempo  = 0x10000
	bassDataFloat    = 0x40000000
	bassPosDecode    = 0x10000000
)

var (
	extraMu     sync.Mutex
	extraLoaded bool
	haveFX      bool
)

// loadExtras loads bassmix.dll (needed) and bass_fx.dll (speed; optional) from YARG's plugins.
func loadExtras(gameDir string) error {
	if err := load(gameDir); err != nil {
		return err
	}
	extraMu.Lock()
	defer extraMu.Unlock()
	if extraLoaded {
		return nil
	}
	folder := plugin(gameDir)
	mix := windows.NewLazyDLL(filepath.Join(folder, "bassmix.dll"))
	for _, n := range []string{"BASS_Mixer_StreamCreate", "BASS_Mixer_StreamAddChannel"} {
		p := mix.NewProc(n)
		if err := p.Find(); err != nil {
			return errors.New("YARG's audio mixer, bassmix.dll, was not found. Install YARG on the Game tab first.")
		}
		procs[n] = p
	}
	for _, n := range []string{"BASS_ChannelGetData"} {
		p := windows.NewLazyDLL(filepath.Join(folder, "bass.dll")).NewProc(n)
		if err := p.Find(); err != nil {
			return err
		}
		procs[n] = p
	}
	fx := windows.NewLazyDLL(filepath.Join(folder, "bass_fx.dll"))
	p := fx.NewProc("BASS_FX_TempoCreate")
	if p.Find() == nil {
		procs["BASS_FX_TempoCreate"] = p
		haveFX = true
	}
	extraLoaded = true
	return nil
}

// PCM is a song decoded to 16-bit stereo at Rate.
type PCM struct {
	Samples []int16 // interleaved left, right
}

// Frames is the PCM's length in frames.
func (p *PCM) Frames() int { return len(p.Samples) / 2 }

// DecodeSong mixes the song's audio files (OGG, Opus, MP3, WAV, FLAC; each file's bytes) into one
// stereo PCM at Rate. Files BASS can't read are skipped; none readable is an error.
func DecodeSong(gameDir string, files [][]byte) (*PCM, error) {
	if err := loadExtras(gameDir); err != nil {
		return nil, err
	}
	mixer := uint32(call("BASS_Mixer_StreamCreate", Rate, 2, bassStreamDecode|bassSampleFloat|bassMixerEnd))
	if mixer == 0 {
		return nil, fmt.Errorf("The song could not be mixed (BASS error %d).", errorCode())
	}
	defer call("BASS_StreamFree", uintptr(mixer))
	var pinned [][]byte
	var handles []uint32
	defer func() {
		for _, h := range handles {
			call("BASS_StreamFree", uintptr(h))
		}
	}()
	for _, data := range files {
		if len(data) == 0 {
			continue
		}
		h := uint32(call("BASS_StreamCreateFile", 1, uintptr(unsafe.Pointer(&data[0])), 0, uintptr(len(data)),
			bassStreamDecode|bassSampleFloat))
		if h == 0 {
			continue
		}
		pinned = append(pinned, data)
		handles = append(handles, h)
		call("BASS_Mixer_StreamAddChannel", uintptr(mixer), uintptr(h), 0)
	}
	if len(handles) == 0 {
		return nil, errors.New("None of the song's audio files could be read.")
	}
	pcm := &PCM{}
	buf := make([]float32, 16384)
	for {
		n := int32(call("BASS_ChannelGetData", uintptr(mixer), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*4)|bassDataFloat))
		if n <= 0 {
			break
		}
		for _, v := range buf[:n/4] {
			pcm.Samples = append(pcm.Samples, int16(math.Max(-32768, math.Min(32767, float64(v)*32767))))
		}
	}
	_ = pinned
	return pcm, nil
}

// Source fills out (interleaved stereo float32) from the stream's current frame and returns how many
// frames it wrote; fewer than asked ends the stream.
type Source func(out []float32) int

// Stream is the chart editor's output. Only one is open at a time.
type Stream struct {
	src     Source
	decoder uint32 // the stream the source fills
	out     uint32 // what plays: the tempo stream, or the decoder itself without bass_fx
	base    float64
	speed   float64
}

var (
	streamMu   sync.Mutex
	openStream *Stream
	streamProc = syscall.NewCallback(fillStream)
)

func fillStream(handle, buffer, length, user uintptr) uintptr {
	streamMu.Lock()
	s := openStream
	streamMu.Unlock()
	if s == nil || s.decoder != uint32(handle) {
		return streamProcEnd
	}
	frames := int(length) / 8
	out := unsafe.Slice((*float32)(*(*unsafe.Pointer)(unsafe.Pointer(&buffer))), frames*2)
	n := s.src(out)
	r := uintptr(n * 8)
	if n < frames {
		r |= streamProcEnd
	}
	return r
}

// PlayStream stops any open editor stream and plays src at speed (1 = normal; below 1 needs
// bass_fx.dll, else it plays at normal speed). startSeconds is what Position adds to the time played.
func PlayStream(gameDir string, src Source, startSeconds, speed, volume float64) (*Stream, error) {
	if err := loadExtras(gameDir); err != nil {
		return nil, err
	}
	StopStream()
	s := &Stream{src: src, base: startSeconds, speed: 1}
	flags := uintptr(bassSampleFloat)
	useFX := haveFX && speed < 0.999
	if useFX {
		flags |= bassStreamDecode
	}
	s.decoder = uint32(call("BASS_StreamCreate", Rate, 2, flags, streamProc, 0))
	if s.decoder == 0 {
		return nil, fmt.Errorf("The sound device could not play (BASS error %d).", errorCode())
	}
	s.out = s.decoder
	if useFX {
		s.out = uint32(call("BASS_FX_TempoCreate", uintptr(s.decoder), bassFXFreeSource))
		if s.out == 0 {
			call("BASS_StreamFree", uintptr(s.decoder))
			return nil, fmt.Errorf("The speed change could not be set up (BASS error %d).", errorCode())
		}
		call("BASS_ChannelSetAttribute", uintptr(s.out), bassAttribTempo, uintptr(math.Float32bits(float32((speed-1)*100))))
		s.speed = speed
	}
	setVolume(s.out, volume)
	streamMu.Lock()
	openStream = s
	streamMu.Unlock()
	call("BASS_ChannelPlay", uintptr(s.out), 0)
	return s, nil
}

// Position is the song time being heard, in seconds.
func (s *Stream) Position() float64 {
	if s == nil {
		return 0
	}
	pos := int64(call("BASS_ChannelGetPosition", uintptr(s.out), bassPosByte))
	if pos < 0 {
		return s.base
	}
	// A tempo stream reports its source's position, so no speed scaling is needed.
	return s.base + float64(pos)/(Rate*8)
}

// Playing says whether the stream is still playing.
func (s *Stream) Playing() bool {
	return s != nil && call("BASS_ChannelIsActive", uintptr(s.out)) == 1
}

// StopStream stops the open editor stream, if any, and reports whether there was one.
func StopStream() bool {
	streamMu.Lock()
	s := openStream
	openStream = nil
	streamMu.Unlock()
	if s == nil {
		return false
	}
	call("BASS_ChannelStop", uintptr(s.out))
	call("BASS_StreamFree", uintptr(s.out))
	if s.out != s.decoder {
		call("BASS_StreamFree", uintptr(s.decoder))
	}
	return true
}

// CurrentStream is the open editor stream, or nil.
func CurrentStream() *Stream {
	streamMu.Lock()
	defer streamMu.Unlock()
	return openStream
}

const (
	bassStreamAutoFree = 0x40000
	streamProcPush     = ^uintptr(0) // STREAMPROC_PUSH
)

// PlayNow plays a short sound at once over whatever is playing (interleaved stereo float32 at Rate),
// for the chart editor's record mode. Each sound is its own stream, freed when it ends.
func PlayNow(gameDir string, samples []float32, volume float64) {
	if len(samples) == 0 || loadExtras(gameDir) != nil {
		return
	}
	if procs["BASS_StreamPutData"] == nil {
		p := windows.NewLazyDLL(filepath.Join(plugin(gameDir), "bass.dll")).NewProc("BASS_StreamPutData")
		if p.Find() != nil {
			return
		}
		procs["BASS_StreamPutData"] = p
	}
	h := uint32(call("BASS_StreamCreate", Rate, 2, bassSampleFloat|bassStreamAutoFree, streamProcPush, 0))
	if h == 0 {
		return
	}
	setVolume(h, volume)
	call("BASS_StreamPutData", uintptr(h), uintptr(unsafe.Pointer(&samples[0])), uintptr(len(samples)*4)|streamProcEnd)
	call("BASS_ChannelPlay", uintptr(h), 0)
}

// StemMix is one stem made from a multichannel file: its channels, each with a left and right gain.
type StemMix struct {
	Channels    []int
	Left, Right []float64
}

// DecodeMogg decodes a multichannel Ogg Vorbis file (a Rock Band mogg's audio) into one stereo PCM at
// Rate per stem, each the mix of its channels with their gains.
func DecodeMogg(gameDir string, ogg []byte, stems []StemMix) ([]*PCM, error) {
	if err := loadExtras(gameDir); err != nil {
		return nil, err
	}
	if len(ogg) == 0 {
		return nil, errors.New("The song has no audio.")
	}
	h := uint32(call("BASS_StreamCreateFile", 1, uintptr(unsafe.Pointer(&ogg[0])), 0, uintptr(len(ogg)),
		bassStreamDecode|bassSampleFloat))
	if h == 0 {
		return nil, fmt.Errorf("The song's audio could not be read (BASS error %d).", errorCode())
	}
	defer call("BASS_StreamFree", uintptr(h))
	var info channelInfo
	if call("BASS_ChannelGetInfo", uintptr(h), uintptr(unsafe.Pointer(&info))) == 0 || info.chans == 0 || info.freq == 0 {
		return nil, errors.New("The song's audio could not be read.")
	}
	chans := int(info.chans)
	out := make([]*PCM, len(stems))
	for i := range out {
		out[i] = &PCM{}
	}
	clamp := func(v float64) int16 { return int16(math.Max(-32768, math.Min(32767, v*32767))) }
	buf := make([]float32, chans*4096)
	for {
		n := int32(call("BASS_ChannelGetData", uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*4)|bassDataFloat))
		if n <= 0 {
			break
		}
		frames := int(n) / 4 / chans
		for i, st := range stems {
			p := out[i]
			for f := 0; f < frames; f++ {
				row := buf[f*chans : f*chans+chans]
				var l, r float64
				for k, ch := range st.Channels {
					if ch < chans {
						l += float64(row[ch]) * st.Left[k]
						r += float64(row[ch]) * st.Right[k]
					}
				}
				p.Samples = append(p.Samples, clamp(l), clamp(r))
			}
		}
	}
	runtime.KeepAlive(ogg)
	if int(info.freq) != Rate {
		for _, p := range out {
			p.Samples = resample(p.Samples, int(info.freq), Rate)
		}
	}
	return out, nil
}

// resample changes interleaved stereo samples from one rate to another (linear).
func resample(in []int16, from, to int) []int16 {
	frames := len(in) / 2
	n := int(int64(frames) * int64(to) / int64(from))
	out := make([]int16, 0, n*2)
	for i := 0; i < n; i++ {
		pos := float64(i) * float64(from) / float64(to)
		a := int(pos)
		t := pos - float64(a)
		b := min(a+1, frames-1)
		for c := 0; c < 2; c++ {
			v := float64(in[a*2+c])*(1-t) + float64(in[b*2+c])*t
			out = append(out, int16(v))
		}
	}
	return out
}
