# UGate Dev Desktop

Android 嵌入式设备调试桌面工具,基于 [Wails 3](https://v3.wails.io) + [htmx](https://htmx.org)。

| 功能 | 实现 |
|------|------|
| 列出 / 选择设备 | `adb devices -l`,未授权/离线设备置灰;只有一台可用设备时自动选中 |
| 框选二维码 → 设备输入 | 点击后隐藏本窗口并冻结所有显示器的画面,在显示器上拖拽框选二维码所在区域(Esc / 右键取消),只识别选区,再 `adb shell input text '<内容>' && input keyevent 66`,即像 HID 扫码枪一样追加回车 |
| 串口信号 | 枚举串口,按所选波特率(8N1)写入信号,默认 `1010`;支持文本/十六进制、行结束符 CR/LF/CRLF |

## 运行

需要:Go 1.27.3+、`wails3` CLI(`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`,版本要与 `go.mod` 里的 Wails 一致)、`adb` 在 `PATH` 中。没有 Node/npm 依赖,htmx 已内置于 `internal/web/static`。

```
wails3 dev          # 开发模式:改动 Go / 模板 / 静态文件后自动重建重启
wails3 build        # 生成 bin/ugate-dev-desktop(.exe)
wails3 run          # 构建并运行
wails3 task darwin:package   # 仅 macOS:在 bin/ 下组装并 ad-hoc 签名的 .app
go test ./...
```

## 依赖版本

Go 版本写在 `go.mod` 的 `go` 指令里(当前 `go 1.27.3`)。CI 用 `actions/setup-go` 的 `go-version-file: go.mod` 跟随它,所以升级只需要改 `go.mod` 并提交。

| 依赖 | 版本 |
|------|------|
| Go | 1.27.3 |
| `github.com/wailsapp/wails/v3` | v3.1.0 |
| `github.com/kbinani/screenshot` | v0.0.0-20250624051815-089614a94018 |
| `github.com/makiuchi-d/gozxing` | v0.1.1 |
| `go.bug.st/serial` | v1.8.0 |

升级(改完跑 `go test ./...`,再让 CI 跑三平台构建):

```
go mod edit -go=1.27.3   # 新的 Go 版本
go get -u ./...          # 直接依赖 + 间接依赖
go mod tidy
```

`wails3` CLI 也要跟 `github.com/wailsapp/wails/v3` 同版本,否则 `wails3 build` 生成的资源和库不匹配(图标、`.syso`、`Info.plist`):

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

## 结构

```
main.go                  组装:把具体实现接到各包声明的接口上,交给 Wails
window.go                把 Wails 窗口适配成 scan.Concealer
internal/adb             adb 封装。Runner 接口隔离进程调用,Client 可用假 Runner 测试
internal/serialio        串口 Lister / Writer 接口 + System 实现 + 载荷编码
internal/qr              Decoder 接口 + ZXing 实现(多种二值化 + 反色重试)
internal/screen          本机截图
internal/overlay         框选:每个显示器一个全屏覆盖窗口(Opener 接口),Picker 实现 scan.Selector
internal/scan            编排:隐藏窗口 → 冻结各显示器 → 用户框选 → 裁剪(带留白)→ 解码(依赖 Displays/Selector/Decoder/Concealer 接口)
internal/web             htmx 前端:模板、静态资源、HTTP handler(依赖 DeviceService/Scanner/SerialService 接口)
```

接口都由**使用方**声明,具体类型在 `main.go` 里组装;`web` 包的测试全部使用假实现,不依赖 adb、串口或屏幕。

UI 是服务端渲染的 HTML 片段:Wails 的 asset server 直接挂载 `web.Server.Handler()`,htmx 通过普通 HTTP 请求局部刷新,无需 JS 绑定。

## 应用图标

源文件是 `build/appicon.svg`。各平台图标由它生成:

1. 把 SVG 渲染成 1024×1024 透明背景的 `build/appicon.png`(SVG 含 `feDropShadow` 滤镜,用浏览器渲染最可靠)。
2. `wails3 task common:generate:icons` 生成 `build/windows/icon.ico`(16–256)和 `build/darwin/icons.icns`;构建时会自动执行。

修改 SVG 后重复第 1 步即可。

## CI / 发布(GitHub Actions)

仓库地址:<https://github.com/ahaodev/agatedebug>。工作流在 `.github/workflows/`,按目标平台拆成独立文件,互不依赖、并行(异步)执行:**只有推送 `v*` 标签才会自动触发生成/测试/构建**,日常 push 与 PR 不会跑 CI。

| 文件 | 触发 | 内容 |
|------|------|------|
| `release.yml` | 推送 `v*` 标签(唯一自动入口)、手动 | 并行调用下面三个平台工作流(各自上传产物)→ 汇总 → `gh release create` 发布 release 与 `checksums.txt` |
| `linux-amd64.yml` | 由 `release.yml` 调用(`workflow_call`)、手动 | `gofmt` / `go vet` / `go test`,Linux 原生构建(GTK4 + WebKitGTK 6.0),打包 `tar.gz` |
| `windows-amd64.yml` | 由 `release.yml` 调用(`workflow_call`)、手动 | `gofmt` / `go vet` / `go test`,Windows 原生构建(`windows-latest`, `CGO_ENABLED=0`) |
| `darwin-arm64.yml` | 由 `release.yml` 调用(`workflow_call`)、手动 | `gofmt` / `go vet` / `go test`,macOS Apple Silicon 原生构建(cgo),组装并 ad-hoc 签名 `.app` |

三个平台工作流都是独立文件、各自跑在自己的 runner 上,构建立即并行开始;`release.yml` 只用 `publish` 一步把它们汇合,所以某个平台失败不会取消另外两个(仍能拿到已构建平台的日志与产物)。只想验证/构建单个平台时,在 Actions 里选 `CI · <平台>` → Run workflow。

> 注:macOS 的 arm64 runner 标签就是 `macos-15`(Intel 的是 `macos-15-intel` / `macos-15-large`),没有 `macos-15-arm64` 这个标签。

发布产物:

| 平台 | 文件 | 说明 |
|------|------|------|
| Linux x86_64 | `ugate-dev-desktop-linux-amd64.tar.gz` | 原生 CGO 构建,依赖系统 GTK4 + WebKitGTK 6.0 |
| Windows x86_64 | `ugate-dev-desktop-windows-amd64.exe` | `CGO_ENABLED=0`,`-H windowsgui` |
| macOS Apple Silicon | `ugate-dev-desktop-darwin-arm64.zip` | `.app` 包,已 ad-hoc 签名(未公证) |

发版只需打标签推送:

```
git tag v0.1.0
git push origin v0.1.0
```

注意事项:

- Linux 构建需要 GTK4/WebKitGTK 6.0 开发包(`libgtk-4-dev`、`libwebkitgtk-6.0-dev`);Wails 默认 Linux 后端不是 GTK3,`go vet` / `go test` 也要先装好这些头文件才能编译 app 包。
- macOS 产物是 ad-hoc 签名(Apple Silicon 上能直接运行),但没有公证,首次打开仍需右键 → 打开,或 `xattr -dr com.apple.quarantine /Applications/UGate\ Dev\ Desktop.app`。要做真正的免提示分发,需加 Developer ID 证书与公证密钥,再调用 `wails3 tool sign --notarize`。
- 发布用的是工作流自带的 `GITHUB_TOKEN`(`permissions: contents: write`),不需要额外配置 secret。
- 标签带 `-`(如 `v0.1.0-rc1`)会自动标记为 prerelease;macOS 包的版本号会用标签覆盖 `Info.plist` 里的版本。

## 已知限制

- `adb input text` 只能输入可见 ASCII;包含中文等字符的二维码会被拒绝并提示,而不是输入乱码。
- 框选时画面是冻结的截图:二维码需要在点击"框选区域并识别"之前就显示在屏幕上(本窗口会先隐藏,不会遮挡)。
