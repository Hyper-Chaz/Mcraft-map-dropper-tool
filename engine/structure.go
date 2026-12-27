package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// structureFile is what MapDrop needs from a .mcstructure file. Files hold other labels too, which vary with the game
// version and the tool that wrote them, so everything that isn't known is stepped over.
type structureFile struct {
	Size    [3]int32
	Layers  [][]int32 // which palette entry is at each place, and which one shares the place (water)
	Palette []map[string]any
	Data    map[int]map[string]any // sign text, chest contents and so on, by place
}

var errStructure = errors.New("This structure file is damaged or incomplete. Try downloading it again.")

type tagReader struct {
	b []byte
	p int
}

func (r *tagReader) take(n int) []byte {
	if n < 0 || n > len(r.b)-r.p {
		panic(errStructure)
	}
	r.p += n
	return r.b[r.p-n : r.p]
}

func (r *tagReader) byte() byte { return r.take(1)[0] }
func (r *tagReader) int() int32 { return int32(binary.LittleEndian.Uint32(r.take(4))) }
func (r *tagReader) str() string {
	return string(r.take(int(binary.LittleEndian.Uint16(r.take(2)))))
}

// count reads a length, which can't be more than the bytes that are left.
func (r *tagReader) count() int {
	n := int(r.int())
	if n < 0 || n > len(r.b)-r.p {
		panic(errStructure)
	}
	return n
}

// skip steps over a value of any type.
func (r *tagReader) skip(t byte, depth int) {
	if depth > 64 {
		panic(errStructure)
	}
	switch t {
	case 1:
		r.take(1)
	case 2:
		r.take(2)
	case 3, 5:
		r.take(4)
	case 4, 6:
		r.take(8)
	case 7:
		r.take(r.count())
	case 8:
		r.str()
	case 9:
		e, n := r.byte(), r.int()
		if e == 0 && n > 0 || n < 0 {
			panic(errStructure)
		}
		for range n {
			r.skip(e, depth+1)
		}
	case 10:
		r.each(func(t byte, _ string) { r.skip(t, depth+1) })
	case 11:
		r.take(4 * r.count())
	case 12:
		r.take(8 * r.count())
	default:
		panic(errStructure)
	}
}

// each goes through the labels of a compound. f must read or skip the value.
func (r *tagReader) each(f func(t byte, name string)) {
	for {
		t := r.byte()
		if t == 0 {
			return
		}
		f(t, r.str())
	}
}

// ints reads a list or an array of whole numbers.
func (r *tagReader) ints(t byte) []int32 {
	if t == 9 {
		if e := r.byte(); e != 3 {
			if n := r.int(); n != 0 {
				panic(errStructure)
			}
			return nil
		}
	} else if t != 11 {
		panic(errStructure)
	}
	n := r.count()
	b := r.take(4 * n)
	out := make([]int32, n)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

// compound reads a whole compound as it is.
func (r *tagReader) compound() map[string]any {
	at := r.p
	r.skip(10, 0)
	var m map[string]any
	dec := nbt.NewDecoderWithEncoding(bytes.NewReader(append([]byte{10, 0, 0}, r.b[at:r.p]...)), nbt.LittleEndian)
	dec.AllowZero = true
	if dec.Decode(&m) != nil {
		panic(errStructure)
	}
	return m
}

func parseStructure(b []byte) (s *structureFile, err error) {
	defer func() {
		if e := recover(); e != nil {
			s, err = nil, errStructure
		}
	}()
	s = &structureFile{Data: map[int]map[string]any{}}
	r := &tagReader{b: b}
	if r.byte() != 10 {
		return nil, errStructure
	}
	r.str()
	in := func(t byte, f func(t byte, name string)) { // only a compound can be looked into
		if t != 10 {
			r.skip(t, 0)
			return
		}
		r.each(f)
	}
	palettes := 0
	r.each(func(t byte, name string) {
		switch name {
		case "size":
			if n := r.ints(t); len(n) == 3 {
				copy(s.Size[:], n)
			}
		case "structure":
			in(t, func(t byte, name string) {
				switch {
				case name == "block_indices" && t == 9:
					e, n := r.byte(), r.int()
					for range max(0, n) {
						s.Layers = append(s.Layers, r.ints(e))
					}
				case name == "palette":
					in(t, func(t byte, _ string) { // the game always calls it "default"
						if palettes++; palettes > 1 {
							r.skip(t, 0)
							return
						}
						in(t, func(t byte, name string) {
							switch {
							case name == "block_palette" && t == 9:
								e, n := r.byte(), r.int()
								if e != 10 && n != 0 {
									panic(errStructure)
								}
								for range max(0, n) {
									s.Palette = append(s.Palette, r.compound())
								}
							case name == "block_position_data" && t == 10:
								r.each(func(t byte, name string) {
									i, err := strconv.Atoi(name)
									if t != 10 || err != nil {
										r.skip(t, 0)
										return
									}
									s.Data[i] = r.compound()
								})
							default:
								r.skip(t, 0)
							}
						})
					})
				default:
					r.skip(t, 0)
				}
			})
		default:
			r.skip(t, 0)
		}
	})
	n := int64(1)
	for _, d := range s.Size {
		if d <= 0 || d > 4096 {
			return nil, errors.New("There are no blocks in this structure file.")
		}
		n *= int64(d)
	}
	if len(s.Layers) == 0 || len(s.Palette) == 0 {
		return nil, errors.New("There are no blocks in this structure file.")
	}
	if n > math.MaxInt32 || int64(len(s.Layers[0])) < n {
		return nil, errStructure
	}
	return s, nil
}

// structureName gives a structure file the ending that the reader goes by, as phones sometimes save one under another.
func structureName(file, name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".mcstructure") {
		return name
	}
	head := make([]byte, 4)
	f, err := os.Open(file)
	if err != nil {
		return name
	}
	defer f.Close()
	if n, _ := f.Read(head); n < 4 || head[0] != 10 || head[1] != 0 || head[2] != 0 || head[3] > 12 {
		return name
	}
	if i := strings.Index(strings.ToLower(name), ".mcstructure"); i > 0 {
		return name[:i] + ".mcstructure"
	}
	return strings.TrimSuffix(name, filepath.Ext(name)) + ".mcstructure"
}
