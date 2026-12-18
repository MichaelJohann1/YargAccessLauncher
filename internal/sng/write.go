package sng

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"os"
)

// Packed is one file to put in a package.
type Packed struct {
	Name string
	Data []byte
}

// Build makes a .sng package: the metadata pairs (song.ini's entries) and the files, each masked
// with a new random seed.
func Build(metadata [][2]string, files []Packed) ([]byte, error) {
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	var mask [256]byte
	for i := range mask {
		mask[i] = seed[i%16] ^ byte(i)
	}
	le := binary.LittleEndian
	var meta bytes.Buffer
	for _, p := range metadata {
		binary.Write(&meta, le, int32(len(p[0])))
		meta.WriteString(p[0])
		binary.Write(&meta, le, int32(len(p[1])))
		meta.WriteString(p[1])
	}
	indexLen := 0
	for _, f := range files {
		if len(f.Name) == 0 || len(f.Name) > 255 {
			return nil, errors.New("sng: a file name must be 1 to 255 bytes: " + f.Name)
		}
		indexLen += 1 + len(f.Name) + 16
	}
	start := 6 + 4 + 16 + 16 + meta.Len() + 16 + indexLen + 8
	total := 0
	for _, f := range files {
		total += len(f.Data)
	}
	var out bytes.Buffer
	out.Grow(start + total)
	out.WriteString("SNGPKG")
	binary.Write(&out, le, uint32(1))
	out.Write(seed)
	binary.Write(&out, le, int64(meta.Len()+8))
	binary.Write(&out, le, uint64(len(metadata)))
	out.Write(meta.Bytes())
	binary.Write(&out, le, int64(indexLen+8))
	binary.Write(&out, le, uint64(len(files)))
	pos := start
	for _, f := range files {
		out.WriteByte(byte(len(f.Name)))
		out.WriteString(f.Name)
		binary.Write(&out, le, int64(len(f.Data)))
		binary.Write(&out, le, int64(pos))
		pos += len(f.Data)
	}
	binary.Write(&out, le, int64(total))
	for _, f := range files {
		masked := make([]byte, len(f.Data))
		for i, b := range f.Data {
			masked[i] = b ^ mask[i&0xFF]
		}
		out.Write(masked)
	}
	return out.Bytes(), nil
}

// Write saves a package to path, through a temporary file so a failed save never leaves half a
// package.
func Write(path string, metadata [][2]string, files []Packed) error {
	data, err := Build(metadata, files)
	if err != nil {
		return err
	}
	tmp := path + ".saving"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ReadAll is every packed file, unmasked, in the package's order.
func (f *File) ReadAll() []Packed {
	var out []Packed
	for _, n := range f.Names {
		if b, err := f.Read(n); err == nil {
			out = append(out, Packed{Name: n, Data: b})
		}
	}
	return out
}
