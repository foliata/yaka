package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The tables slim drops must be the ones only crash reports read: growing stacks,
// collecting garbage and recovering from panics go through the same part of the program.
const slimProgram = `package main

import (
	"fmt"
	"runtime"
	"strings"
)

type node struct {
	next *node
	text string
}

//go:noinline
func deep(n int, last *node) (string, int) {
	var room [40]int
	room[n%40] = n
	here := &node{last, strings.Repeat("я", n%7)}
	if n == 0 {
		runtime.GC()
		long := 0
		for ; here != nil; here = here.next {
			long += len(here.text)
		}
		return fmt.Sprint(long), 0
	}
	text, sum := deep(n-1, here)
	return text, sum + room[n%40]
}

func caught(f func()) (out string) {
	defer func() { out = fmt.Sprint(recover()) }()
	f()
	return
}

func main() {
	fmt.Println(deep(20000, nil))
	fmt.Println(caught(func() { var p *node; _ = p.next.text }))
	fmt.Println(caught(func() { _ = []int{1}[len(caught(func() { panic("ы") }))] }))
	done := make(chan int)
	for i := range 50 {
		go func() { _, n := deep(500+i, nil); done <- n }()
	}
	sum := 0
	for range 50 {
		sum += <-done
	}
	pc, _, _, _ := runtime.Caller(0)
	fmt.Println(sum, runtime.FuncForPC(pc).Name())
}
`

func TestSlimKeepsTheProgramRunning(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	source, program := filepath.Join(dir, "main.go"), filepath.Join(dir, "main.wasm")
	if err := os.WriteFile(source, []byte(slimProgram), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		build := exec.Command("go", append(append([]string{"build", "-ldflags=-s -w", "-o", program}, args...), source)...)
		build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if len(args) > 0 {
			if err := slim(program, true); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(node, "--stack-size=8192", filepath.Join(runtime.GOROOT(), "lib/wasm/wasm_exec_node.js"), program)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return string(out)
	}
	want := run()
	before, _ := os.Stat(program)
	if !strings.Contains(want, "main.main") || !strings.Contains(want, "nil pointer") {
		t.Fatalf("the test program says %q", want)
	}
	replace := map[string]string{}
	if direct, err := findDirectly(dir, replace); !direct || err != nil {
		t.Fatal("runtime.findfunc is not the one findDirectly knows", err)
	}
	overlay, err := overlayFile(dir, replace)
	if err != nil {
		t.Fatal(err)
	}
	if got := run("-overlay=" + overlay); got != want {
		t.Errorf("after slim: %q, want %q", got, want)
	}
	after, _ := os.Stat(program)
	t.Logf("%d bytes before, %d after", before.Size(), after.Size())
	if after.Size() > before.Size()*9/10 {
		t.Error("slim leaves the program as big as it was")
	}
}
