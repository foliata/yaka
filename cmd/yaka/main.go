// Command yaka is Yaka's pure-Go engineering, data-packing, sync and release CLI,
// replacing the legacy Node.js scripts under scripts/.
package main

import (
	"fmt"
	"os"
)

const usage = `yaka — Yaka 纯 Go 工程与数据工具链

用法：
  go run ./cmd/yaka pack [--src data] [--out data/library.yaka]
      将语料目录编译为紧凑二进制包 data/library.yaka，并同步 data/versions.json 与 data/deploy.json

  go run ./cmd/yaka sync-korpus [--korpus ../korpus] [--search-only]
      从 korpus 导出最新教材与搜索索引，执行去词首大写重音与 usage-forms 构建，直接打包进 data/library.yaka

  go run ./cmd/yaka versions
      校验 data/versions.json 与 data/library.yaka，刷新 data/deploy.json 课程计数

  go run ./cmd/yaka bump --version X.Y.Z --entry-file <txt> [--dry]
      递增版本号并同步写入 data/versions.json、package.json、mygo.json 与 data/deploy.json

  go run ./cmd/yaka android-prepare
      构建 dist/ 并准备 android-www/ 及 android/app/build.gradle 版本戳

  go run ./cmd/yaka android-release
      签名构建 Android Release APK 并校验签名、上传对应 GitHub Release

  go run ./cmd/yaka publish [message] [--dry]
      通过 GitHub API 比对 blob 哈希并增量推送工作树

  go run ./cmd/yaka auto-publish [--check] [--dry] [--min-versions N]
      自动构建、校验并发布待上线版本

  go run ./cmd/yaka scenes [name ...]
      渲染 GLSL 场景并从 emblem 生成全套应用图标与 favicon
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	sub := os.Args[1]
	args := os.Args[2:]
	var err error
	switch sub {
	case "pack":
		err = cmdPack(args)
	case "sync-korpus":
		err = cmdSyncKorpus(args)
	case "versions":
		err = cmdVersions(args)
	case "bump":
		err = cmdBump(args)
	case "android-prepare":
		err = cmdAndroidPrepare(args)
	case "android-release":
		err = cmdAndroidRelease(args)
	case "publish":
		err = cmdPublish(args)
	case "auto-publish":
		err = cmdAutoPublish(args)
	case "scenes":
		err = cmdScenes(args)
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n%s", sub, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "yaka %s: %v\n", sub, err)
		os.Exit(1)
	}
}
