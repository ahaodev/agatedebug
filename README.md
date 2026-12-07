# UGate Dev Desktop

Android 嵌入式设备调试桌面工具,基于 [Wails 3](https://v3.wails.io) + [htmx](https://htmx.org)。

| 功能 | 实现 |
|------|------|
| 列出 / 选择设备 | `adb devices -l`,未授权/离线设备置灰;只有一台可用设备时自动选中 |
| 框选二维码 → 设备输入 | 点击后隐藏本窗口并冻结所有显示器的画面,在显示器上拖拽框选二维码所在区域(Esc / 右键取消),只识别选区,再 `adb shell input text '<内容>' && input keyevent 66`,即像 HID 扫码枪一样追加回车 |
| 串口信号 | 枚举串口,按所选波特率(8N1)写入信号,默认 `1010`;支持文本/十六进制、行结束符 CR/LF/CRLF |

## 运行

需要:Go 1.26+、`wails3` CLI(`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`)、`adb` 在 `PATH` 中。没有 Node/npm 依赖,htmx 已内置于 `internal/web/static`。

```
wails3 dev          # 开发模式:改动 Go / 模板 / 静态文件后自动重建重启
wails3 build        # 生成 bin/ugate-dev-desktop.exe
wails3 package      # 打包安装程序
go test ./...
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
3. Linux 的 deb/rpm/AppImage 直接使用 `appicon.png`。

修改 SVG 后重复第 1 步即可。

## CI / 发布(Forgejo Actions)

工作流在 `.forgejo/workflows/`:

| 文件 | 触发 | 内容 |
|------|------|------|
| `ci.yml` | push 到 `main`、PR | `gofmt` / `go vet` / `go test`,Linux 原生构建(GTK+WebKitGTK),Windows 交叉构建 |
| `release.yml` | 推送 `v*` 标签 | 在 Docker/Linux runner 上构建 linux/amd64(原生 CGO)与 windows/amd64(交叉编译)→ 打包 → 通过 API 创建 Forgejo release 并上传资产 + `checksums.txt` |

发版只需打标签推送:

```
git tag v0.1.0
git push ssh v0.1.0        # ssh = ssh://git@192.168.8.6:3222/ucorg/ugate-dev-desktop.git
```

注意事项:

- 只需要一个 Docker/Linux runner(`ubuntu-latest` 标签;改成你 runner 上实际的标签)。
- macOS 不在 CI 里构建:Wails 的 darwin 后端是 Objective-C + Cocoa/WebKit,必须有真实的 macOS(Xcode)runner。在 Mac 上 `wails3 build` 后手动上传 `.app` 即可;以后有了 macOS runner,取消 `release.yml` 里 darwin 两行的注释就能自动发布。
- 创建 release 用的是仓库 Actions 密钥 `ACCESS_TOKEN`(需 `write:repository` 权限);未配置时回退到工作流自带的 `secrets.GITHUB_TOKEN`。两者都没有写权限时发布 job 会 401/403。
- 标签带 `-`(如 `v0.1.0-rc1`)会自动标记为 prerelease。

## 已知限制

- `adb input text` 只能输入可见 ASCII;包含中文等字符的二维码会被拒绝并提示,而不是输入乱码。
- 框选时画面是冻结的截图:二维码需要在点击"框选区域并识别"之前就显示在屏幕上(本窗口会先隐藏,不会遮挡)。
