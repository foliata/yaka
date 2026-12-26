<p align="center">
  <img src="web/public/icons/icon-192.png" width="76" height="76" alt="">
</p>
<h1 align="center">Yaka</h1>
<p align="center"><strong>Учим русский</strong> · 跟着《大学俄语》学俄语</p>
<p align="center">
  <a href="https://foliata.github.io/yaka/">开始学习</a>　·　<a href="https://foliata.github.io/yaka/download.html">下载应用</a>　·　<a href="https://foliata.github.io/yaka/brand.html">关于 Yaka</a>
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

Yaka 把《大学俄语》前三册的单词、词组、语法、翻译和课文按课次放在一起。选一册，挑一课，从俄语想中文，或切到汉译俄。遇到陌生词，可以查变形、读例句，也可以在「查词与课文」里找它出现过的地方。

- **背卡**　按空格显示答案，按 1–4 选择「忘了、模糊、记得、轻松」。下一次复习分别安排在 10 分钟、1 天、3 天和 14 天后。
- **阅读**　打开「课文与对话」逐篇读。搜索可以省略重音。第一册第 8 课原文暂缺，词组从第二册开始，翻译练习在第三册。
- **续学**　首页「继续学习」接着上次的位置打开。网页版首次联网加载并完成缓存后可以离线学习。真人录音需要联网，播放失败时尝试系统朗读。

进度保存在本机。同一浏览器、同一站点下的 MyGo 页面和经典版共用评分。独立桌面应用使用自己的本地存储。学习计划、查出处和自建卡组的导入备份在「更多」中打开网页版工具。

<details>
<summary>在经典版导入自己的词组卡</summary>

进入词组页，打开「⋯ → 导入内容」。表格每行一张卡，用 Tab 分开俄语、中文和可选的逐词语法。

~~~text
высокоскоростн[о]й п[о]езд	高铁	形容词/阳性/单数|名词/阳性/单数
~~~

用方括号圈出重读元音，ё 自带重音。逐词语法用竖线分词，斜线分隔同一个词的标签。也可以导入带有 `cards` 数组的 JSON，卡片字段包括 `ru`、`zh`、`tag`、`note` 和 `grammar`。

</details>

## 本地运行

桌面端使用 Go 1.27.3 或更新版本。运行下面的命令即可打开 MyGo 原生窗口，三册教材、字体和封面都随程序一起打包。

~~~sh
go run .
~~~

网页构建另需 Node.js 20+。在仓库根目录运行 `npm run dev`，访问 [localhost:5173](http://127.0.0.1:5173/)。修改源码后重新运行命令生成页面。

| 命令 | 用途 |
| --- | --- |
| `go tool mygo build` | 为当前平台打包原生应用到 `build/` |
| `npm run build` | 编译 WebAssembly，生成可独立部署的 `dist/` 和词组单文件版 `dist/single.html` |
| `npm run check` | 运行 Go 数据与界面测试，构建并检查站点 |
| `npm run test:browser` | 在构建后用 Playwright 和 Chromium 验证离线学习、评分与经典版 |

## 源码与内容

[MyGo](https://github.com/egoist/mygo) 用同一套 Go 视图绘制原生窗口和浏览器画布。浏览器通过 WebAssembly 在本机运行，静态站点可以直接托管在 GitHub Pages。

| 目录 | 职责 |
| --- | --- |
| [internal/reader](internal/reader) | 选书、课次、练习、阅读、检索和本地进度 |
| [internal/study](internal/study) | 解析课程数据，生成与经典版一致的卡片 ID |
| [cmd/site](cmd/site) | 网站构建和本地预览 |
| [web](web) | WebAssembly 入口、品牌页、经典版模板和离线资源 |
| [scenes](scenes) | 封面与徽章的着色器、列车短片的 Blender 场景 |
| [scripts](scripts) · [tests](tests) | 内容同步、打包和浏览器回归 |

学习内容来自 [Korpus](https://github.com/foliata/korpus)。默认读取同级仓库，也可以设置 `KORPUS_DIR`。运行 `npm run korpus:sync` 同步教材和索引，或用 `npm run korpus:sync -- --search-only` 只更新经典版课文搜索。来源版本记录在 [korpus.lock.json](korpus.lock.json)。更新内容后重新构建，嵌入的数据才会随应用更新。

网页朗读复用 [Tango](https://github.com/foliata/tango) 的播放器和 Wikimedia Commons 录音。用 `npm run tango:check` 检查锁定版本，`npm run tango:sync` 更新播放器。[字体许可](data/fonts/OFL.txt) · [设计约定](DESIGN.md) · [更新记录](https://foliata.github.io/yaka/changelog.html)
