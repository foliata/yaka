# Android 打包

Yaka 使用 Capacitor 9 承载 MyGo 的 WebAssembly 构建。应用标识为 `com.ruzhcards.app`，资源目录为 `android-www/`。准备 Go 1.27.3+、Node.js、JDK 21 和 Android SDK，首次创建本地 Android 工程时运行以下命令。

~~~sh
npm install
go run ./cmd/yaka android-prepare
npx cap add android
~~~

每次更新后运行 `go run ./cmd/yaka android-prepare && npx cap sync android`，再进入 `android/` 运行 `./gradlew assembleDebug`。Windows 下可以直接运行 `npm run android:debug`。

教材、搜索索引、字体和封面均嵌入 WebAssembly，短片随包提供。原书 PDF 和真人录音需要联网。应用与浏览器的本机进度各自保存。版本戳由准备脚本从更新记录读取。

签名发布命令 `go run ./cmd/yaka android-release` 使用发布机已有的签名配置，构建并校验后将 `Yaka-Android.apk` 和带版本号的 APK 上传到对应的 GitHub Release。
