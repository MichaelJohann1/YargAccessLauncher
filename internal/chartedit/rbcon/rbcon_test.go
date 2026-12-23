package rbcon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const testDTA = `; a custom
(mysong
   (name "My \qSong\q")
   (artist 'The Band')
   (master TRUE)
   (song
      (name "songs/mysong/mysong")
      (tracks
         ((drum (0 1 2 3))
          (bass 4)
          (guitar (5 6))
          (vocals 7)))
      (crowd_channels 10 11)
      (pans (-1.0 1.0 -1.0 1.0 0.0 -1.0 1.0 0.0 -1.0 1.0 -1.0 1.0))
      (vols (0.0 0.0 0.0 0.0 -6.0 0.0 0.0 0.0 0.0 0.0 -3.0 -3.0))
      (cores (-1 -1 -1 -1 -1 1 1 -1 -1 -1 -1 -1))
      (hopo_threshold 170))
   (context 2000 {some code (here)})
   (rank (drum 242) (guitar 0) (bass 300) (vocals 140) (keys 0) (real_keys 0) (band 250))
   (preview 30000 60000)
   (year_released 1999)
   (album_name "First Album")
   (album_track_number 3)
   (genre rock)
   (song_length 200000)
   (encoding utf8))
;Song authored by Someone Else
(other
   (name "Second")
   (artist "Other")
   (author "Real Charter")
   (song (name "songs/other/other") (tracks ((guitar (0 1)))) (pans (-1 1)) (vols (0 0)) (cores (1 1)))
   (rank (guitar 409)))
(broken (name "No location"))
`

func TestReadSongs(t *testing.T) {
	songs := ReadSongs([]byte(testDTA))
	if len(songs) != 2 {
		t.Fatalf("%d songs, want 2", len(songs))
	}
	s := songs[0]
	if s.Node != "mysong" || s.Name != `My "Song"` || s.Artist != "The Band" || s.SubName() != "mysong" {
		t.Errorf("song: %+v", s)
	}
	if s.Charter != "Someone Else" {
		t.Errorf("charter %q; YARG reads the comment after the song too", s.Charter)
	}
	if songs[1].Charter != "Real Charter" {
		t.Errorf("second charter %q", songs[1].Charter)
	}
	if !s.HasPreview || s.PreviewStart != 30000 || s.PreviewEnd != 60000 || s.Year != 1999 || s.AlbumTrack != 3 || s.Hopo != 170 {
		t.Errorf("details: %+v", s)
	}
	if len(s.Tracks["drum"]) != 4 || len(s.Tracks["guitar"]) != 2 || s.Tracks["bass"][0] != 4 {
		t.Errorf("tracks: %v", s.Tracks)
	}
	in := s.Ini()
	want := map[string]string{
		"name": `My "Song"`, "artist": "The Band", "album": "First Album", "genre": "rock", "year": "1999",
		"album_track": "3", "preview_start_time": "30000", "preview_end_time": "60000", "song_length": "200000",
		"hopo_frequency": "170",
		// drums 242: four of 124 151 178 242; bass 300 on the guitar tiers (139 176 221 267): four.
		"diff_drums": "4", "diff_drums_real": "4", "diff_bass": "4", "diff_vocals": "1", "diff_vocals_harm": "1",
		"diff_band": "3",
	}
	for k, v := range want {
		if in.Get(k) != v {
			t.Errorf("ini %s = %q, want %q", k, in.Get(k), v)
		}
	}
	for _, k := range []string{"diff_guitar", "diff_keys", "diff_keys_real", "diff_bass_real"} {
		if in.Has(k) {
			t.Errorf("ini has %s = %q", k, in.Get(k))
		}
	}
	if d := songs[1].Difficulties(); d["diff_guitar"] != 6 || d["diff_guitar_real"] != 6 {
		t.Errorf("second difficulties %v", d)
	}
}

func TestStems(t *testing.T) {
	s := ReadSongs([]byte(testDTA))[0]
	stems := s.Stems()
	var names []string
	for _, st := range stems {
		names = append(names, st.Name)
	}
	if got := filepath.Join(names...); got != filepath.Join("drums", "bass", "guitar", "vocals", "crowd", "song") {
		t.Fatalf("stems %v", names)
	}
	song := stems[5]
	if len(song.Channels) != 2 || song.Channels[0] != 8 || song.Channels[1] != 9 {
		t.Errorf("song channels %v", song.Channels)
	}
	// Channel 0 is panned hard left at 0 dB; channel 4 (bass) is centred at -6 dB.
	d := stems[0]
	if math.Abs(d.Left[0]-1) > 1e-9 || math.Abs(d.Right[0]) > 1e-9 {
		t.Errorf("drum channel 0 gains %v %v", d.Left[0], d.Right[0])
	}
	g := math.Pow(10, -6.0/20) * math.Cos(math.Pi/4)
	if b := stems[1]; math.Abs(b.Left[0]-g) > 1e-9 || math.Abs(b.Right[0]-g) > 1e-9 {
		t.Errorf("bass gains %v %v, want %v", b.Left[0], b.Right[0], g)
	}
}

func TestCON(t *testing.T) {
	big := make([]byte, 3*blockSize+100)
	for i := range big {
		big[i] = byte(i * 7)
	}
	data := WriteCON([]File{
		{Name: "songs/songs.dta", Data: []byte(testDTA)},
		{Name: "songs/mysong/mysong.mid", Data: []byte("MThd fake")},
		{Name: "songs/mysong/mysong.mogg", Data: big},
	})
	file := filepath.Join(t.TempDir(), "mysong_rb3con")
	os.WriteFile(file, data, 0o644)
	if !IsCON(file) {
		t.Fatal("not seen as a CON")
	}
	c, err := OpenCON(file)
	if err != nil {
		t.Fatal(err)
	}
	dta, err := c.ReadFile("songs/songs.dta")
	if err != nil || string(dta) != testDTA {
		t.Fatalf("songs.dta: %v %q", err, dta)
	}
	if b, _ := c.ReadFile("songs/mysong/mysong.mogg"); !bytes.Equal(b, big) {
		t.Error("the mogg reads back different")
	}
	if b, _ := c.ReadFile("SONGS/MYSONG/MYSONG.MID"); string(b) != "MThd fake" {
		t.Errorf("mid by another case: %q", b)
	}
	if b, err := c.ReadFile("songs/none.mid"); b != nil || err != nil {
		t.Error("a missing file should be nil")
	}
}

// TestSplitBlocks reads a file whose blocks aren't in a row: each next block number is in the hash
// block before its group.
func TestSplitBlocks(t *testing.T) {
	data := WriteCON([]File{{Name: "a.bin", Data: make([]byte, 3*blockSize)}})
	// Make a.bin blocks 3, 1, 2 (each block's bytes say its order) and clear the consecutive flag.
	table := data[BlockLocation(0, 1):]
	table[40] &^= 0x40
	table[47] = 3
	for order, b := range []int{3, 1, 2} {
		at := BlockLocation(b, 1)
		for i := 0; i < blockSize; i++ {
			data[at+int64(i)] = byte(order + 1)
		}
	}
	hash := BlockLocation(0, 1) - blockSize // the hash block before the first group
	next := map[int]int{3: 1, 1: 2}
	for b, n := range next {
		p := hash + int64(b*24+21)
		data[p], data[p+1], data[p+2] = 0, 0, byte(n)
	}
	file := filepath.Join(t.TempDir(), "split")
	os.WriteFile(file, data, 0o644)
	c, err := OpenCON(file)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.ReadFile("a.bin")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []byte{1, 2, 3} {
		if b[i*blockSize] != want || b[i*blockSize+blockSize-1] != want {
			t.Fatalf("block %d is %d, want %d", i, b[i*blockSize], want)
		}
	}
}

func TestBlockLocation(t *testing.T) {
	for _, c := range []struct {
		block, shift int
		want         int64
	}{
		{0, 0, 0xC000}, {169, 1, 0xC000 + 169*4096}, {170, 0, 0xC000 + 172*4096}, {170, 1, 0xC000 + 174*4096},
		{28900, 0, 0xC000 + (28900+171+2)*4096},
	} {
		if got := BlockLocation(c.block, c.shift); got != c.want {
			t.Errorf("BlockLocation(%d, %d) = %d, want %d", c.block, c.shift, got, c.want)
		}
	}
}

func TestMogg(t *testing.T) {
	m := make([]byte, 16)
	binary.LittleEndian.PutUint32(m, 10)
	binary.LittleEndian.PutUint32(m[4:], 12)
	copy(m[12:], "OggS")
	if ogg, err := MoggOgg(m); err != nil || string(ogg) != "OggS" {
		t.Errorf("version 10: %q %v", ogg, err)
	}
	for _, v := range []uint32{11, 12, 13, 240} {
		binary.LittleEndian.PutUint32(m, v)
		if _, err := MoggOgg(m); err != ErrEncrypted {
			t.Errorf("version %d: %v, want encrypted", v, err)
		}
	}
}

func TestArt(t *testing.T) {
	// A 4x4 DXT1 image: one block, every pixel colour 0, which is pure red.
	b := make([]byte, 32+8)
	b[1] = 4
	binary.LittleEndian.PutUint32(b[2:], 8)
	binary.LittleEndian.PutUint16(b[7:], 4)
	binary.LittleEndian.PutUint16(b[9:], 4)
	binary.LittleEndian.PutUint16(b[32:], 0xF800)
	out := ArtPNG(b)
	if out == nil {
		t.Fatal("no PNG")
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, bl, _ := img.At(2, 2).RGBA(); r>>8 != 255 || g != 0 || bl != 0 {
		t.Errorf("pixel %d %d %d", r>>8, g>>8, bl>>8)
	}
	if ArtPNG([]byte("short")) != nil {
		t.Error("junk art should be nil")
	}
}
