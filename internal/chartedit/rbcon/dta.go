package rbcon

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// A songs.dta is a list of nodes: (name value value (child ...) ...). Values are bare words and numbers,
// "text", 'symbols' or {code}; a ';' starts a comment that runs to the end of the line.

// Node is one value in a .dta: a word, a text, or a list of nodes.
type Node struct {
	Text   []byte // the raw bytes of a word or text
	Quoted bool   // the value was "text"
	List   []*Node
	IsList bool
	Start  int // byte offsets of the node in the file
	End    int
}

// Name is a list's first word ("" for an empty list or one that starts with a list).
func (n *Node) Name() string {
	if !n.IsList || len(n.List) == 0 || n.List[0].IsList {
		return ""
	}
	return string(n.List[0].Text)
}

// Child is the first child list with the name, or nil.
func (n *Node) Child(name string) *Node {
	if n == nil || !n.IsList {
		return nil
	}
	for _, c := range n.List[min(1, len(n.List)):] {
		if c.IsList && c.Name() == name {
			return c
		}
	}
	return nil
}

// Values is a list's nodes after its name.
func (n *Node) Values() []*Node {
	if n == nil || !n.IsList || len(n.List) < 1 {
		return nil
	}
	return n.List[1:]
}

// ParseDTA reads every top-level node of a .dta. It is forgiving: a missing ')' ends the node at the
// end of the file.
func ParseDTA(data []byte) []*Node {
	p := &dtaParser{b: data}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		p.i = 3
	}
	var out []*Node
	for {
		n := p.next()
		if n == nil {
			return out
		}
		if n.IsList {
			out = append(out, n)
		}
	}
}

type dtaParser struct {
	b []byte
	i int
}

func (p *dtaParser) skip() {
	for p.i < len(p.b) {
		c := p.b[p.i]
		switch {
		case c == ';':
			for p.i < len(p.b) && p.b[p.i] != '\n' {
				p.i++
			}
		case c <= ' ':
			p.i++
		default:
			return
		}
	}
}

// next reads one node, or nil at the end of the file or a ')'.
func (p *dtaParser) next() *Node {
	p.skip()
	if p.i >= len(p.b) {
		return nil
	}
	start := p.i
	switch c := p.b[p.i]; c {
	case ')':
		return nil
	case '(':
		p.i++
		n := &Node{IsList: true, Start: start}
		for {
			k := p.next()
			if k == nil {
				break
			}
			n.List = append(n.List, k)
		}
		if p.i < len(p.b) && p.b[p.i] == ')' {
			p.i++
		}
		n.End = p.i
		return n
	case '"', '\'':
		p.i++
		s := p.i
		for p.i < len(p.b) && p.b[p.i] != c {
			p.i++
		}
		n := &Node{Text: p.b[s:p.i], Quoted: c == '"', Start: start}
		if p.i < len(p.b) {
			p.i++
		}
		n.End = p.i
		return n
	case '{':
		depth := 0
		for p.i < len(p.b) {
			switch p.b[p.i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			p.i++
			if depth == 0 {
				break
			}
		}
		return &Node{Text: p.b[start:p.i], Start: start, End: p.i}
	}
	for p.i < len(p.b) {
		c := p.b[p.i]
		if c <= ' ' || c == '(' || c == ')' || c == ';' {
			break
		}
		p.i++
	}
	if p.i == start { // a lone '}'
		p.i++
	}
	return &Node{Text: p.b[start:p.i], Start: start, End: p.i}
}

// decodeText turns a .dta text into a string: UTF-8 unless the song says latin1 or the bytes aren't
// UTF-8 (YARGDTAReader.DecodeString), and \q is a quotation mark.
func decodeText(b []byte, latin1 bool) string {
	var s string
	if !latin1 && utf8.Valid(b) {
		s = string(b)
	} else {
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	}
	return strings.ReplaceAll(s, `\q`, `"`)
}

func atoi(n *Node) (int, bool) {
	if n == nil || n.IsList {
		return 0, false
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(n.Text)))
	if err != nil {
		f, err2 := strconv.ParseFloat(strings.TrimSpace(string(n.Text)), 64)
		if err2 != nil {
			return 0, false
		}
		v = int(f)
	}
	return v, true
}

func atof(n *Node) (float64, bool) {
	if n == nil || n.IsList {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(n.Text)), 64)
	return v, err == nil
}

// numbers is a node's values as numbers, read through one level of list: (pans -1 1) and
// (pans (-1 1)) are the same.
func numbers(vals []*Node) []float64 {
	var out []float64
	for _, v := range vals {
		if v.IsList {
			out = append(out, numbers(v.List)...)
			continue
		}
		if f, ok := atof(v); ok {
			out = append(out, f)
		}
	}
	return out
}

func ints(vals []*Node) []int {
	var out []int
	for _, f := range numbers(vals) {
		out = append(out, int(f))
	}
	return out
}
