package main

import (
	"log"
	"os"
	"os/exec"

	"github.com/klauspost/compress/zstd"
)

// pack compresses the program for web/program.js to unpack. The zstd command packs a
// tenth smaller than the library, which stands in for it where it is not installed
// and where the build should be quick.
func pack(src, dst string, small bool) error {
	if small {
		if tool, err := exec.LookPath("zstd"); err == nil {
			cmd := exec.Command(tool, "-q", "-f", "--ultra", "-22", "--long=25", "--no-check", src, "-o", dst)
			cmd.Stderr = os.Stderr
			if err = cmd.Run(); err != nil {
				return err
			}
			return os.Chmod(dst, 0644)
		}
		log.Print("没有找到 zstd 命令，程序会大一成左右")
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	level := zstd.SpeedDefault
	if small {
		level = zstd.SpeedBestCompression
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(level), zstd.WithEncoderCRC(false))
	if err != nil {
		return err
	}
	return os.WriteFile(dst, enc.EncodeAll(b, nil), 0644)
}
