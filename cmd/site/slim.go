package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// findDirectly has the runtime find a function by its number, which is what its address
// is in WebAssembly, and not through a table with sixteen entries for each. The table
// takes two megabytes, and a browser holds it twice. slim empties it then.
func findDirectly(work string, replace map[string]string) (bool, error) {
	name := filepath.Join(runtime.GOROOT(), "src/runtime/symtab.go")
	b, err := os.ReadFile(name)
	if err != nil {
		return false, err
	}
	const from, to = "\tx := uintptr(pcOff) + datap.text - datap.minpc", "\t// Find the ftab entry.\n"
	src := string(b)
	i, j := strings.Index(src, from), strings.Index(src, to)
	if i < 0 || j < i || strings.Count(src, from) != 1 || !strings.Contains(src[i:j], "\tidx := ffb.idx + uint32(ffb.subbuckets[i])\n") || !strings.Contains(src, "\tconst nsub = uintptr(len(findfuncbucket{}.subbuckets))\n") {
		return false, nil
	}
	src = src[:i] + "\tidx := pcOff - datap.ftab[0].entryoff\n\n" + src[j:]
	src = strings.Replace(src, "\tconst nsub = uintptr(len(findfuncbucket{}.subbuckets))\n", "", 1)
	file := filepath.Join(work, "symtab.go")
	replace[name] = file
	return true, os.WriteFile(file, []byte(src), 0644)
}

// slim drops the tables that tell a crash report the file and line of a call, which
// neither -s nor -w does and which are a fifteenth of the download. Reports still name
// every function. What the garbage collector and stack growth read stays as it was.
// With direct it drops the table that findDirectly made useless, too.
func slim(program string, direct bool) error {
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
	if direct {
		if err = dropFinder(memory); err != nil {
			return err
		}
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

// pclntab is how the table of functions starts: a mark, then the sizes of an instruction
// and of a pointer.
var pclntab = []byte{0xf1, 0xff, 0xff, 0xff, 0, 0, 1, 8}

// dropLines empties the file, line and inlining tables of every function. Offset 0
// stands for a table that is not there.
func dropLines(memory []byte) error {
	le := binary.LittleEndian
	at := bytes.Index(memory, pclntab)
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

// dropFinder empties runtime.findfunctab. Every function takes up 1<<16 addresses there,
// sixteen buckets of its number and sixteen zeros.
func dropFinder(memory []byte) error {
	le := binary.LittleEndian
	at := bytes.Index(memory, pclntab)
	if at < 0 {
		return errors.New("程序里找不到 pclntab")
	}
	count, funcs := int(le.Uint64(memory[at+8:])), at+int(le.Uint64(memory[at+8+8*7:]))
	var table []byte
	first := le.Uint32(memory[funcs:])
	for i := range count {
		if le.Uint32(memory[funcs+8*i:]) != first+uint32(i) {
			return errors.New("函数的编号不连续")
		}
		for range 16 {
			table = append(le.AppendUint32(table, uint32(i)), make([]byte, 16)...)
		}
	}
	// The first function has the number zero, and the last fewer buckets.
	if count < 3 {
		return errors.New("程序里没有函数")
	}
	table = table[16*20 : len(table)-16*20]
	from := bytes.Index(memory, table)
	if from < 0 {
		return errors.New("程序里找不到 findfunctab")
	}
	clear(memory[from : from+len(table)])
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
