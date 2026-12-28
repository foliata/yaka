package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"os/exec"

	"github.com/ulikunitz/xz/lzma"
)

// pack compresses a file for web/lzma.js to unpack. The xz command packs tighter than
// the library, which stands in for it where it is not installed.
func pack(src, dst string, small bool) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	packed, err := xz(raw, small)
	if err != nil {
		log.Print("xz 命令用不了，下载会大一些：", err)
		if packed, err = lzmaPack(raw); err != nil {
			return err
		}
	}
	return os.WriteFile(dst, packed, 0644)
}

func xz(raw []byte, small bool) ([]byte, error) {
	preset := "1"
	if small {
		preset = "9e"
	}
	cmd := exec.Command("xz", "-c", "--format=lzma", "--lzma1=preset="+preset+",dict=32MiB,lc=3,lp=0,pb=0")
	cmd.Stdin, cmd.Stderr = bytes.NewReader(raw), os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if len(out) < 13 {
		return nil, fmt.Errorf("只写出 %d 字节", len(out))
	}
	// From a pipe xz leaves the size open; the browser wants it to make room at once.
	binary.LittleEndian.PutUint64(out[5:], uint64(len(raw)))
	return out, nil
}

func lzmaPack(raw []byte) ([]byte, error) {
	var out bytes.Buffer
	w, err := lzma.WriterConfig{Properties: &lzma.Properties{LC: 3}, DictCap: 1 << 25, SizeInHeader: true, Size: int64(len(raw))}.NewWriter(&out)
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(raw); err == nil {
		err = w.Close()
	}
	return out.Bytes(), err
}
