package song

import (
	"bufio"
	"bytes"
	"strings"
)

// Ini is a song.ini's [song] section, keeping its keys in order and their spelling. Lines outside
// [song] are kept as they were.
type Ini struct {
	keys   []string
	vals   map[string]string // by lower-case key
	before []string          // lines before [song]
	after  []string          // other sections after it
}

// ReadIni reads a song.ini. A missing [song] header is treated as if the file started with one.
func ReadIni(data []byte) *Ini {
	in := &Ini{vals: map[string]string{}}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	state := 0 // 0 before [song], 1 in it, 2 after
	sawHeader := false
	var lines []string
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			sec := strings.ToLower(strings.TrimSpace(t[1 : len(t)-1]))
			switch {
			case sec == "song" && state == 0:
				state, sawHeader = 1, true
				continue
			case state == 1:
				state = 2
			}
		}
		if state == 0 && !sawHeader && strings.Contains(t, "=") {
			state = 1
		}
		switch state {
		case 0:
			in.before = append(in.before, l)
		case 1:
			k, v, ok := strings.Cut(l, "=")
			if !ok || strings.TrimSpace(k) == "" {
				continue
			}
			in.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		default:
			in.after = append(in.after, l)
		}
	}
	return in
}

// Get is a key's value, "" when missing. Keys are matched without case.
func (in *Ini) Get(key string) string {
	if in == nil || in.vals == nil {
		return ""
	}
	return in.vals[strings.ToLower(key)]
}

// Has says whether the key is set.
func (in *Ini) Has(key string) bool {
	if in == nil || in.vals == nil {
		return false
	}
	_, ok := in.vals[strings.ToLower(key)]
	return ok
}

// Set sets a key, adding it at the end when new.
func (in *Ini) Set(key, value string) {
	if in.vals == nil {
		in.vals = map[string]string{}
	}
	lk := strings.ToLower(key)
	if _, ok := in.vals[lk]; !ok {
		in.keys = append(in.keys, key)
	}
	in.vals[lk] = value
}

// Delete removes a key.
func (in *Ini) Delete(key string) {
	lk := strings.ToLower(key)
	if _, ok := in.vals[lk]; !ok {
		return
	}
	delete(in.vals, lk)
	for i, k := range in.keys {
		if strings.ToLower(k) == lk {
			in.keys = append(in.keys[:i], in.keys[i+1:]...)
			break
		}
	}
}

// Map is the values by lower-case key, as chartfile reads them.
func (in *Ini) Map() map[string]string {
	out := map[string]string{}
	if in != nil {
		for k, v := range in.vals {
			out[k] = v
		}
	}
	return out
}

// Pairs is the [song] entries in order, with lower-case keys, as a .sng package's metadata.
func (in *Ini) Pairs() [][2]string {
	var out [][2]string
	if in == nil {
		return nil
	}
	for _, k := range in.keys {
		out = append(out, [2]string{strings.ToLower(k), in.vals[strings.ToLower(k)]})
	}
	return out
}

// Bytes is the song.ini text, with Windows line ends.
func (in *Ini) Bytes() []byte {
	var b strings.Builder
	for _, l := range in.before {
		b.WriteString(l + "\r\n")
	}
	b.WriteString("[song]\r\n")
	for _, k := range in.keys {
		b.WriteString(k + " = " + in.vals[strings.ToLower(k)] + "\r\n")
	}
	for _, l := range in.after {
		b.WriteString(l + "\r\n")
	}
	return []byte(b.String())
}
