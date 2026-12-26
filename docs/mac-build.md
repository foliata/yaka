# macOS 原生应用

用 Go 1.27.3+ 和 Xcode 命令行工具在仓库根目录构建。MyGo 版本由 Go 模块锁定。开发时运行 `go run .`。

~~~sh
go tool mygo build -platform darwin/arm64 -sign - -skip-notarize
codesign --verify --deep --strict build/darwin-arm64/Yaka.app
go tool mygo build -platform darwin/amd64 -sign - -skip-notarize -skip-dmg
~~~

两种架构的原生应用位于 `build/darwin-arm64/` 和 `build/darwin-amd64/`。以上命令采用本地临时签名。打包工作流将 Apple 芯片的磁盘映像命名为 `Yaka-mac.dmg`，两种架构的压缩包分别为 `Yaka-mac.zip` 和 `Yaka-mac-intel.zip`。

教材、字体、封面和列车短片都随应用打包。学习进度写入用户的应用配置目录。通过「更多 → 导入与备份」迁移浏览器或旧桌面应用导出的备份。
