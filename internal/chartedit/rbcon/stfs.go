// Package rbcon reads Rock Band songs the way YARG does: packed CON files (the STFS package format),
// their songs.dta song lists, the .mogg audio, and the album art in gen/.
package rbcon

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// The STFS layout (YARG.Core CONFile / CONFileStream).
const (
	blockSize      = 4096
	blocksPerGroup = 170
	headerSize     = 0xC000 // 49152: the first block
	listingSize    = 64
)

// Listing is one file or folder in a CON.
type Listing struct {
	Name       string // full path inside the CON, like songs/name/name.mid
	Flags      byte
	BlockCount int
	FirstBlock int
	PathIndex  int
	Length     int
}

func (l Listing) contiguous() bool { return l.Flags&0x40 != 0 }

// IsDir says the listing is a folder.
func (l Listing) IsDir() bool { return l.Flags&0x80 != 0 }

// CON is an open packed Rock Band file.
type CON struct {
	Path     string
	shift    int
	Listings []Listing
}

// IsCON says the file starts with an STFS magic (CON, LIVE or PIRS) and is long enough to be one.
func IsCON(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() <= headerSize {
		return false
	}
	var magic [4]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return false
	}
	switch string(magic[:]) {
	case "CON ", "LIVE", "PIRS":
		return true
	}
	return false
}

// BlockLocation is where a data block starts in the file (CONFileStream.CalculateBlockLocation): every
// 170 blocks, and every 28900, have hash blocks before them.
func BlockLocation(block, shift int) int64 {
	n := 0
	if block >= blocksPerGroup {
		n += (block/blocksPerGroup + 1) << shift
		if block >= blocksPerGroup*blocksPerGroup {
			n += (block/(blocksPerGroup*blocksPerGroup) + 1) << shift
		}
	}
	return headerSize + int64(n+block)*blockSize
}

// OpenCON reads a CON's file table.
func OpenCON(path string) (*CON, error) {
	if !IsCON(path) {
		return nil, errors.New("not a CON file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var b [4]byte
	if _, err := f.ReadAt(b[:4], 832); err != nil {
		return nil, err
	}
	v := int(int32(uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])))
	shift := 1
	if ((v+4095)&0xF000)>>12 == 11 {
		shift = 0
	}
	if _, err := f.ReadAt(b[:2], 892); err != nil {
		return nil, err
	}
	size := blockSize * (int(b[0]) | int(b[1])<<8)
	if _, err := f.ReadAt(b[:3], 894); err != nil {
		return nil, err
	}
	first := int(b[0])<<16 | int(b[1])<<8 | int(b[2])
	table := make([]byte, size)
	if _, err := f.ReadAt(table, BlockLocation(first, shift)); err != nil && err != io.EOF {
		return nil, err
	}
	c := &CON{Path: path, shift: shift}
	for p := 0; p+listingSize <= len(table) && table[p] != 0; p += listingSize {
		e := table[p : p+listingSize]
		idx := int(int16(uint16(e[50])<<8 | uint16(e[51])))
		prefix := ""
		if idx >= 0 {
			if idx >= len(c.Listings) {
				return nil, fmt.Errorf("the CON's file table is out of order")
			}
			prefix = c.Listings[idx].Name + "/"
		}
		c.Listings = append(c.Listings, Listing{
			Name:       prefix + string(e[:e[40]&0x3F]),
			Flags:      e[40] & 0xC0,
			BlockCount: int(e[41]) | int(e[42])<<8 | int(e[43])<<16,
			FirstBlock: int(e[47]) | int(e[48])<<8 | int(e[49])<<16,
			PathIndex:  idx,
			Length:     int(int32(uint32(e[52])<<24 | uint32(e[53])<<16 | uint32(e[54])<<8 | uint32(e[55]))),
		})
	}
	return c, nil
}

// Find is the listing with the name (YARG matches it exactly; this ignores case too).
func (c *CON) Find(name string) *Listing {
	for i := range c.Listings {
		if c.Listings[i].Name == name {
			return &c.Listings[i]
		}
	}
	for i := range c.Listings {
		if strings.EqualFold(c.Listings[i].Name, name) {
			return &c.Listings[i]
		}
	}
	return nil
}

// ReadFile reads a file in the CON by name; a missing file is (nil, nil).
func (c *CON) ReadFile(name string) ([]byte, error) {
	l := c.Find(name)
	if l == nil || l.IsDir() {
		return nil, nil
	}
	return c.Read(*l)
}

// Read reads a listing's bytes (CONFileStream.LoadFile).
func (c *CON) Read(l Listing) ([]byte, error) {
	if l.Length < 0 {
		return nil, errors.New("bad file length in the CON")
	}
	f, err := os.Open(c.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := make([]byte, l.Length)
	block := l.FirstBlock
	if l.contiguous() {
		blocks := blocksPerGroup - block%blocksPerGroup
		chunk := blockSize * blocks
		for done := 0; done < l.Length; {
			n := min(chunk, l.Length-done)
			if _, err := f.ReadAt(out[done:done+n], BlockLocation(block, c.shift)); err != nil {
				return nil, errors.New("could not read a file in the CON")
			}
			done += n
			block += blocks
			blocks = blocksPerGroup
			chunk = blockSize * blocksPerGroup
		}
		return out, nil
	}
	var hash [blockSize]byte
	for i := 0; i < l.BlockCount; i++ {
		at := BlockLocation(block, c.shift)
		n := blockSize
		if i+1 >= l.BlockCount {
			n = l.Length - i*blockSize
		}
		if n < 0 || i*blockSize+n > l.Length {
			return nil, errors.New("bad block count in the CON")
		}
		if _, err := f.ReadAt(out[i*blockSize:i*blockSize+n], at); err != nil {
			return nil, errors.New("could not read a file in the CON")
		}
		if i+1 < l.BlockCount {
			k := block % blocksPerGroup
			hashAt := at - int64(k+1)*blockSize
			if hashAt < 0 {
				return nil, errors.New("bad hash block in the CON")
			}
			if _, err := f.ReadAt(hash[:], hashAt); err != nil {
				return nil, errors.New("could not read a hash block in the CON")
			}
			p := k*24 + 21
			block = int(hash[p])<<16 | int(hash[p+1])<<8 | int(hash[p+2])
		}
	}
	return out, nil
}
