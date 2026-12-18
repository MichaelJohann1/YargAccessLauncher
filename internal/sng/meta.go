package sng

import (
	"encoding/binary"
	"io"
	"os"
	"strings"
)

// ReadMetadata reads only a .sng package's song.ini-style metadata, by lower-case key, without
// loading the packed files (for listing many songs quickly).
func ReadMetadata(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 6+4+16+16)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, &Error{"This is not a .sng file."}
	}
	if string(head[:6]) != string(Magic) {
		return nil, &Error{"This is not a .sng file."}
	}
	size := binary.LittleEndian.Uint64(head[26:])
	count := binary.LittleEndian.Uint64(head[34:])
	if size > 16<<20 {
		return nil, &Error{"The .sng file is damaged."}
	}
	body := make([]byte, size-min(size, 8))
	if _, err := io.ReadFull(f, body); err != nil {
		return nil, &Error{"The .sng file is damaged."}
	}
	out := map[string]string{}
	pos := 0
	str := func() (string, bool) {
		if pos+4 > len(body) {
			return "", false
		}
		n := int(int32(binary.LittleEndian.Uint32(body[pos:])))
		pos += 4
		if n < 0 || pos+n > len(body) {
			return "", false
		}
		s := decode(body[pos : pos+n])
		pos += n
		return s, true
	}
	for k := uint64(0); k < count; k++ {
		key, ok1 := str()
		val, ok2 := str()
		if !ok1 || !ok2 {
			return nil, &Error{"The .sng file is damaged."}
		}
		out[strings.ToLower(key)] = val
	}
	return out, nil
}

// ReadOne reads one packed file (notes.mid, say) without loading the others.
func ReadOne(path, name string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	damaged := &Error{"The .sng file is damaged."}
	head := make([]byte, 6+4+16+8)
	if _, err := io.ReadFull(f, head); err != nil || string(head[:6]) != string(Magic) {
		return nil, &Error{"This is not a .sng file."}
	}
	var mask [256]byte
	for i := range mask {
		mask[i] = head[10+i%16] ^ byte(i)
	}
	metaSize := int64(binary.LittleEndian.Uint64(head[26:]))
	if metaSize < 0 || metaSize > 16<<20 {
		return nil, damaged
	}
	if _, err := f.Seek(metaSize, io.SeekCurrent); err != nil {
		return nil, damaged
	}
	idx := make([]byte, 16)
	if _, err := io.ReadFull(f, idx); err != nil {
		return nil, damaged
	}
	size := int64(binary.LittleEndian.Uint64(idx))
	if size < 8 || size > 16<<20 {
		return nil, damaged
	}
	body := make([]byte, size-8)
	if _, err := io.ReadFull(f, body); err != nil {
		return nil, damaged
	}
	for pos := 0; pos < len(body); {
		n := int(body[pos])
		if pos+1+n+16 > len(body) {
			return nil, damaged
		}
		fn := decode(body[pos+1 : pos+1+n])
		pos += 1 + n
		length := int64(binary.LittleEndian.Uint64(body[pos:]))
		offset := int64(binary.LittleEndian.Uint64(body[pos+8:]))
		pos += 16
		if !strings.EqualFold(fn, name) {
			continue
		}
		if length < 0 || offset < 0 || length > 1<<31 {
			return nil, damaged
		}
		out := make([]byte, length)
		if _, err := f.ReadAt(out, offset); err != nil {
			return nil, damaged
		}
		for i := range out {
			out[i] ^= mask[i&0xFF]
		}
		return out, nil
	}
	return nil, os.ErrNotExist
}
