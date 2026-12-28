package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
)

// slim drops the tables that tell a crash report the file and line of a call, which
// neither -s nor -w does and which are a fifteenth of the download. Reports still name
// every function. What the garbage collector and stack growth read stays as it was.
func slim(program string) error {
	if !strings.HasPrefix(runtime.Version(), "go1.27") {
		return fmt.Errorf("%s 的程序表布局没有核对过，请对照 runtime/symtab.go 的 pcHeader 和 runtime2.go 的 _func 更新 cmd/site/slim.go", runtime.Version())
	}
	module, err := os.ReadFile(program)
	if err != nil {
		return err
	}
	head, from, to, err := dataSection(module)
	if err != nil {
		return err
	}
	base, memory, err := readData(module[from:to])
	if err != nil {
		return err
	}
	if err = dropLines(memory); err != nil {
		return err
	}
	data := writeData(base, memory)
	out := binary.AppendUvarint(slices.Clone(module[:head]), uint64(len(data)))
	out = append(append(out, data...), module[to:]...)
	return os.WriteFile(program, out, 0755)
}

// dataSection finds the section that fills the memory: its length is at head, its
// contents from from up to to.
func dataSection(module []byte) (head, from, to int, err error) {
	for at := 8; at < len(module); {
		id := module[at]
		size, n := binary.Uvarint(module[at+1:])
		if n <= 0 {
			break
		}
		head, from = at+1, at+1+n
		at = from + int(size)
		if id == 11 && at <= len(module) {
			return head, from, at, nil
		}
	}
	return 0, 0, 0, errors.New("wasm: 找不到数据段")
}

// readData lays the segments, which come in any order, out as the program will see them.
func readData(b []byte) (base int, memory []byte, err error) {
	bad := errors.New("wasm: 数据段的格式变了")
	type segment struct {
		at   int
		data []byte
	}
	count, n := binary.Uvarint(b)
	if n <= 0 || count == 0 || count > uint64(len(b)) {
		return 0, nil, bad
	}
	b = b[n:]
	list := make([]segment, count)
	for i := range list {
		if len(b) < 4 || b[0] != 0 || b[1] != 0x41 { // memory 0, i32.const
			return 0, nil, bad
		}
		at, n := leb(b[2:])
		if n <= 0 || at < 0 || b[2+n] != 0x0b {
			return 0, nil, bad
		}
		b = b[2+n+1:]
		size, n := binary.Uvarint(b)
		if n <= 0 || size > uint64(len(b)-n) {
			return 0, nil, bad
		}
		list[i] = segment{at, b[n : n+int(size)]}
		b = b[n+int(size):]
	}
	if len(b) != 0 {
		return 0, nil, bad
	}
	slices.SortStableFunc(list, func(x, y segment) int { return x.at - y.at })
	base = list[0].at
	for _, s := range list {
		if s.at-base < len(memory) {
			return 0, nil, bad
		}
		memory = append(append(memory, make([]byte, s.at-base-len(memory))...), s.data...)
	}
	return base, memory, nil
}

// writeData leaves runs of zeros out, as the memory starts out zero. Browsers take up
// to 100,000 segments.
func writeData(base int, memory []byte) []byte {
	const most = 100_000
	for rest := 64; ; rest *= 2 {
		var out []byte
		count := 0
		for at := 0; at < len(memory); {
			for at < len(memory) && memory[at] == 0 {
				at++
			}
			end, zeros := at, 0
			for i := at; i < len(memory) && zeros < rest; i++ {
				if memory[i] == 0 {
					zeros++
				} else {
					zeros, end = 0, i+1
				}
			}
			if end == at {
				break
			}
			out = appendLeb(append(out, 0, 0x41), base+at)
			out = binary.AppendUvarint(append(out, 0x0b), uint64(end-at))
			out = append(out, memory[at:end]...)
			at = end
			count++
		}
		if count <= most {
			return append(binary.AppendUvarint(nil, uint64(count)), out...)
		}
	}
}

func leb(b []byte) (v, n int) {
	for shift := 0; n < len(b) && n < 5; shift += 7 {
		c := b[n]
		n++
		v |= int(c&0x7f) << shift
		if c < 0x80 {
			if c&0x40 != 0 {
				v |= -1 << (shift + 7)
			}
			return v, n
		}
	}
	return 0, 0
}

func appendLeb(b []byte, v int) []byte {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v == 0 && c&0x40 == 0 || v == -1 && c&0x40 != 0 {
			return append(b, c)
		}
		b = append(b, c|0x80)
	}
}

// The parts of runtime._func that slim reads.
const (
	funcSP      = 16
	funcFile    = 20
	funcLine    = 24
	funcTables  = 28
	funcSize    = 44
	inlineIndex = 2 // abi.PCDATA_InlTreeIndex
)

// dropLines empties the file, line and inlining tables of every function. Offset 0
// stands for a table that is not there.
func dropLines(memory []byte) error {
	le := binary.LittleEndian
	at := bytes.Index(memory, []byte{0xf1, 0xff, 0xff, 0xff, 0, 0, 1, 8})
	if at < 0 {
		return errors.New("程序里找不到 pclntab")
	}
	field := func(i int) int { return int(le.Uint64(memory[at+8+8*i:])) }
	count, tables, funcs := field(0), at+field(6), at+field(7)
	if count <= 0 || tables <= at || funcs <= tables || funcs+8*count > len(memory) {
		return errors.New("pclntab 的格式变了")
	}
	keep, drop := map[uint32]bool{0: true}, map[uint32]bool{}
	var fields []int
	for i := range count {
		f := funcs + int(le.Uint32(memory[funcs+8*i+4:]))
		n := int(le.Uint32(memory[f+funcTables:]))
		if n > 8 {
			return errors.New("runtime._func 的格式变了")
		}
		keep[le.Uint32(memory[f+funcSP:])] = true
		fields = append(fields, f+funcFile, f+funcLine)
		for k := range n {
			if k == inlineIndex {
				fields = append(fields, f+funcSize+4*k)
			} else {
				keep[le.Uint32(memory[f+funcSize+4*k:])] = true
			}
		}
	}
	for _, f := range fields {
		drop[le.Uint32(memory[f:])] = true
		le.PutUint32(memory[f:], 0)
	}
	for off := range drop {
		// Equal tables are stored once, whatever they are for.
		if !keep[off] {
			clear(memory[tables+int(off) : tableEnd(memory, tables+int(off))])
		}
	}
	return nil
}

// tableEnd walks the pairs of steps in value and place up to the zero that ends them.
func tableEnd(b []byte, at int) int {
	for first := true; ; first = false {
		if b[at] == 0 && !first {
			return at + 1
		}
		for range 2 {
			for b[at] >= 0x80 {
				at++
			}
			at++
		}
	}
}
