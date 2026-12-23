package rbcon

import (
	"path"
	"strings"
)

// File is one file to put in a CON made by WriteCON.
type File struct {
	Name string // like songs/name/name.mid
	Data []byte
}

// WriteCON makes a small CON holding the files, each stored in consecutive blocks, with a folder
// listing for every folder in their paths. The tests use it; the editor never writes CON files.
func WriteCON(files []File) []byte {
	type listing struct {
		name   string
		parent int
		dir    bool
		first  int
		blocks int
		length int
	}
	var ls []listing
	dirs := map[string]int{}
	var dirOf func(p string) int
	dirOf = func(p string) int {
		if p == "." || p == "" {
			return -1
		}
		if i, ok := dirs[p]; ok {
			return i
		}
		parent := dirOf(path.Dir(p))
		ls = append(ls, listing{name: path.Base(p), parent: parent, dir: true})
		dirs[p] = len(ls) - 1
		return len(ls) - 1
	}
	block := 1 // block 0 is the file table
	for _, f := range files {
		parent := dirOf(path.Dir(f.Name))
		n := (len(f.Data) + blockSize - 1) / blockSize
		ls = append(ls, listing{name: path.Base(f.Name), parent: parent, first: block, blocks: n, length: len(f.Data)})
		block += n
	}
	const shift = 1
	out := make([]byte, BlockLocation(block, shift)+blockSize)
	copy(out, "CON ")
	out[892], out[893] = 1, 0 // one block of file table, at block 0
	table := out[BlockLocation(0, shift):]
	for i, l := range ls {
		e := table[i*listingSize : (i+1)*listingSize]
		name := l.name
		if len(name) > 40 {
			name = name[:40]
		}
		copy(e, strings.ToValidUTF8(name, "_"))
		flags := byte(0x40)
		if l.dir {
			flags = 0xC0
		}
		e[40] = flags | byte(len(name))
		e[41], e[42], e[43] = byte(l.blocks), byte(l.blocks>>8), byte(l.blocks>>16)
		e[44], e[45], e[46] = e[41], e[42], e[43]
		e[47], e[48], e[49] = byte(l.first), byte(l.first>>8), byte(l.first>>16)
		p := uint16(int16(l.parent))
		e[50], e[51] = byte(p>>8), byte(p)
		e[52], e[53], e[54], e[55] = byte(l.length>>24), byte(l.length>>16), byte(l.length>>8), byte(l.length)
	}
	k := 0
	for _, l := range ls {
		if l.dir {
			continue
		}
		data := files[k].Data
		k++
		for b := 0; b < l.blocks; b++ {
			at := BlockLocation(l.first+b, shift)
			copy(out[at:at+blockSize], data[b*blockSize:min(len(data), (b+1)*blockSize)])
		}
	}
	return out
}
