<p align="center">
  <img src="web/public/icons/icon-192.png" width="76" height="76" alt="">
</p>
<h1 align="center">Yaka</h1>
<p align="center"><strong>Учим русский</strong> · 跟着《大学俄语》学俄语</p>
<p align="center">
  <a href="https://foliata.github.io/yaka/study">开始学习</a>　·　<a href="https://foliata.github.io/yaka/study#/download">下载应用</a>　·　<a href="https://foliata.github.io/yaka/">关于 Yaka</a>
</p>

<p align="center">
  <a href="docs/brand/yaka.mp4"><img src="docs/brand/yaka.webp" alt="暮色中，列车驶过雪原。镜头穿过车窗，停在亮着台灯的书桌前。点击播放完整录屏。" width="800"></a><br>
  <a href="docs/brand/yaka.mp4">观看完整录屏 · 35 秒</a>
</p>

## 从一个词读到一句话

**по́езд** 是列车。加上 **высокоскоростно́й**，就是高铁。等你在课文里读到下面这句话，试着先把它译完，再点开答案。

> Тогда́ мы зака́жем вам биле́т на высокоскоростно́й по́езд.

<details>
<summary>显示答案</summary>

那我们给您订一张高铁票。

**биле́т на по́езд** 是「火车票」。这里的 **на** 后面用第四格，**по́езд** 是非动物阳性名词，单数第四格和第一格同形。

</details>

Yaka 把《大学俄语》前三册的单词、词组、语法、翻译和课文按课次放在一起。选一册，点「词组」就能开始背卡。点顶部标题换课，在「更多」里切到汉译俄。遇到陌生词，可以查变形、读例句和常用搭配，也可以在「查词与课文」里找它出现过的地方。

- **背卡**　按空格显示答案，按 1–4 选择「忘了、模糊、记得、轻松」。下一次复习分别安排在 10 分钟、1 天、3 天和 14 天后。
- **两侧导航**　宽屏时左侧换课，右侧挑卡片。按 `[`、`]` 收起或展开一侧，按 `\` 两侧一起。
- **阅读**　点「更多 → 对话与课文」逐篇读。搜索可以省略重音。第一册第 8 课原文暂缺，翻译练习在第三册。
- **续学**　首页「继续学习」接着上次的位置打开。网页版首次联网加载并完成缓存后可以离线学习。网页真人录音需要联网，播放失败时尝试系统朗读。
- **练习**　在「学习计划」里勾选课次或自选词组。点「更多 → 随机抽查」，再点顶部标题选题数和方向，退出后从首页继续。答完可以直接重练错题。
- **查出处**　输入「长发」或 `длинная` 就能查到 **дли́нные во́лосы**，从原句进入课文，部分课次还可以打开教材 PDF。

## 卡组和备份

在「更多 → 我的卡组」里逐张填写、修改或移除卡组。移除的卡组可以在列表末尾恢复。旧书签会打开对应的 MyGo 页面，首次使用会读取同一站点下已有的学习记录和自建卡组。

浏览器和独立应用分别在本机保存进度。换设备前，打开「更多 → 导入与备份 → 导出完整备份」。在新设备上选择文件，预览后确认恢复。支持 `yaka-backup` 和 `ru-zh-cards-backup`。

多人共用一台设备时，可在「更多 → 设置 → 本机账号」新建、切换、重命名或删除本地账号；每个账号的进度和卡组分开保存，只留在本机，不会上传。

<details>
<summary>从表格或 JSON 批量导入词组卡</summary>

打开「更多 → 导入与备份」，选择文件或直接粘贴。表格每行一张卡，用 Tab 分开俄语、中文和可选的逐词语法。

~~~text
высокоскоростн[о]й п[о]езд	高铁	形容词/阳性/单数|名词/阳性/单数
~~~

用方括号圈出重读元音，ё 自带重音。逐词语法用竖线分词，斜线分隔同一个词的标签。也可以导入带有 `cards` 数组的 JSON，卡片字段包括 `ru`、`zh`、`tag`、`note` 和 `grammar`。

</details>

## 技术栈与本地运行

Yaka 使用 Go 1.27.3+ 和 [MyGo](https://github.com/egoist/mygo) 0.11.1。macOS 和 Windows 编译为原生应用，浏览器用 WebAssembly 运行同一套界面，Android 通过 Capacitor 加载本地 WebAssembly。运行下面的命令即可打开 MyGo 原生窗口，三册教材、字体和封面都随程序一起打包。

~~~sh
go run .
~~~

网页预览运行 `go run ./cmd/site -serve 127.0.0.1:5173`，访问 [localhost:5173](http://127.0.0.1:5173/)。修改源码后重新运行命令。构建网页时装有 `xz` 命令，程序包会更小。除浏览器冒烟测试需要 Node.js 20+ 外，构建、同步和发布工具都由 Go 实现（`go run ./cmd/yaka`）。

`main` 分支只接受 Pull Request：先在分支上提交、开 PR，再合并；不能直接推送、force push 或删除。提交前在本地运行 `npm run check`。发版见[下文](#发版)。

| 命令 | 用途 |
| --- | --- |
| `go tool mygo build` | 为当前平台打包原生应用到 `build/` |
| `go run ./cmd/site` | 编译 WebAssembly，生成可独立部署的 `dist/` |
| `go run ./cmd/site && go test -count=1 ./...` | 构建并运行 Go 数据与界面测试 |
| `node tests/browser-smoke.js` | 在构建后用 Playwright 和 Chromium 验证离线学习、旧书签、导入备份和品牌短片 |
| `go run ./cmd/yaka android-prepare` | 把 MyGo 浏览器构建和视频装入 `android-www/` |

## 发版

- **稳定版**　每天凌晨 04:30（北京时间，GitHub 可能晚半小时左右）由 [Daily release](.github/workflows/deploy.yml) 从 `main` 发到 [foliata.github.io/yaka](https://foliata.github.io/yaka/)。`main` 没有新提交就跳过。合并 PR 不会上线，当天要补发就手动运行这个工作流。
- **alpha**　任何分支每次推送都由 [Alpha](.github/workflows/alpha.yml) 检查，通过后由 [foliata/yaka-alpha](https://github.com/foliata/yaka-alpha) 定时取走，发布到 [foliata.github.io/yaka-alpha](https://foliata.github.io/yaka-alpha/)，不想等就在那边手动运行 Build alpha。地址只有一个，显示最近一次通过检查的提交，网页标题写着分支和提交号。学习进度与正式站分开保存。应用里的「检查更新」、教材 PDF 和网页版链接仍指向正式站。
- **版本号**　用发版当天的日期，如 `2026.12.27`，同一天再发加后缀，如 `2026.12.27.1`。`2.22.1` 等旧版本排在日期版本之前。
- **更新记录**　写进 `data/next-release.txt`，第一行标题，以后每行一条，随 PR 合并，发版后自动清除。没有这个文件时用提交标题，略过 `chore`、`ci`、`docs`、`refactor`、`test` 等维护提交。

发版提交经 PR 合入 `main`。正式站确认更新后打 tag，再构建 macOS 和 Windows 包并发布 Release。打 tag 之前失败的，下一次运行会接着发同一个版本。运行 `go run ./cmd/yaka daily-release --dry` 可以看下一版的计划。

旧的 `auto-publish` 命令会直接推送 `main`，已经删除。Windows 发版机上每 30 分钟运行 `scripts/auto-publish.cmd` 的计划任务需要停用。

## 源码与内容

桌面端内嵌品牌短片，网页端进入「关于 Yaka」时按屏幕方向加载视频。README 的 35 秒录屏记录了原始品牌页的完整开场和五段教材示例。

| 目录 | 职责 |
| --- | --- |
| [internal/reader](internal/reader) | 选书、课次、练习、阅读、检索和本地进度 |
| [internal/study](internal/study) | 课程、词形索引、课文出处与卡片 ID |
| [cmd/site](cmd/site) | 网站构建和本地预览 |
| [cmd/yaka](cmd/yaka) | 纯 Go 语料同步、二进制打包、版本管理与发布 CLI |
| [web](web) | 静态首屏、WebAssembly 启动模板、离线缓存、MyGo 网页端补丁与品牌素材 |
| [scenes](scenes) | 封面与徽章的着色器、列车短片的 Blender 场景 |
| [tests](tests) | 浏览器端到端冒烟回归 |

学习内容来自 [Korpus](https://github.com/foliata/korpus)。默认读取同级仓库，也可以设置 `KORPUS_DIR`。运行 `go run ./cmd/yaka sync-korpus` 同步教材、索引与二进制快照 `data/library.yaka`。来源版本记录在 [korpus.lock.json](korpus.lock.json)。第三册用哪些词组由 [data/phrase-picks.json](data/phrase-picks.json) 决定，Korpus 里保留全部。更新内容后重新构建，嵌入的数据才会随应用更新。

网页朗读已原生内置于 `internal/reader/audio_js.go`（纯 Go WASM，优先播放 Wikimedia Commons 录音，失败回退系统朗读）。[字体许可](data/fonts/OFL.txt) · [设计约定](DESIGN.md) · [更新记录](https://foliata.github.io/yaka/#/changelog)
