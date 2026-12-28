# VRCFaceTracking-Go

简体中文 | [English](README.md)

VRCFaceTracking-Go 是一款 Windows 桌面应用，可通过 OSC 将本地插件提供的面部与眼部追踪数据发送给当前的 VRChat Avatar。应用提供插件输入、Avatar 参数、追踪调节和故障诊断的统一界面。

## 主要功能

- **跟随当前 Avatar。** 监听 VRChat 的 Avatar 切换，读取对应的本地 OSC 配置，只发送该 Avatar 支持的参数。也可以在“设置”中指定备用 Avatar 配置。
- **管理本地插件。** 发现和启用插件，查看插件能力、活动状态、帧率与错误。内置 Steam Link 插件通过本机 OSC 接收眼部和表情追踪数据。
- **调节追踪效果。** 为所有通道或指定通道设置输入校准、响应、平滑及信号丢失处理；互斥组可避免冲突通道同时驱动 Avatar。
- **连接 VRChat OSC。** 自动发现 OSC 输出目标，或手动指定 IP 地址与端口。
- **查看运行情况。** “概览”展示 Avatar 驱动状态、支持与正在驱动的参数、插件输入和 OSC 输出；“诊断”展示启动故障、模块状态和可复制的近期脱敏日志。
- **选择界面语言。** 支持简体中文和英语；可在“设置”中跟随系统或手动选择。系统语言不受支持时回退为英语。

## 项目来源与致谢

VRCFaceTracking-Go 是对 [VRCFaceTracking](https://github.com/benaclejames/VRCFaceTracking) 的独立 Go 语言重新开发，并非 VRCFaceTracking 项目的官方版本，也不代表获得其认可。

**Steam Link** 插件的 OSC 字段映射参考了 Valve 的相关设置文档和 [LinkFT](https://github.com/ykeara/LinkFT)。该插件自行实现映射，没有复用 LinkFT 源码。具体参考资料和适用范围见 [Steam Link 来源说明](plugins/steamlink/README.md#input-evidence-and-limits)。

**PICO 互联（PICO Connect）** 插件的协议 2 数据包解析和表情映射由本项目独立实现。感谢 [UnifiedPicoModule](https://github.com/WolalaQAQ/UnifiedPicoModule) 提供的[协议文档](https://github.com/WolalaQAQ/UnifiedPicoModule/blob/main/docs/protocol.md)和[表情索引定义](https://github.com/WolalaQAQ/UnifiedPicoModule/blob/main/Core/Contracts.cs)。开发时还参考了 [VRCFT 的 PICO 设置指南](https://docs.vrcft.io/docs/hardware/vr/pico/pico4pe)和 [PICO 官方 Unity 面部追踪文档](https://developer.picoxr.com/document/unity/face-tracking/)。协议支持范围见 [PICO 互联插件说明](plugins/pico-connect/README.md#sources-and-limits)。

## Windows 上手

Steam Link 和 PICO Connect 均支持受限运行。打开**概览 → 设备设置**，核对本机端口后选择**允许受限运行并启用**。宿主代收 UDP 数据，PICO Connect 的进程与传输设置也由宿主按需检查。要更换已授权的端口，请先**撤销授权并停用**，在插件设置中保存新端口后重新授权。开发者可参考[权限声明和 SDK 接入说明](docs/plugin-permissions.md)。

首次运行插件时，在“插件”页点击**查看运行权限**，核对来源、ID 和版本。支持受限模式的插件会优先展示受限授权。请核对由宿主代收的本机 UDP 端口。受限插件使用 Windows AppContainer，数据目录仅在本次运行中保留。隔离失败时不会自动切换模式。原生插件可以用你的账户权限访问文件、网络和设备。信任来源后再选择**允许原生运行并启用**。升级后会保留原来的启用偏好，等待授权后启动。普通停用保留授权，选择**撤销授权并停用**可移除授权。插件文件变更后需重新确认。

在“插件”页选择**从 ZIP 安装**，检查插件 ID、版本、发布者和摘要。发布者由作者填写，摘要用于核对内容，两者都不能证明作者身份。支持受限模式和原生模式的本地包。安装后插件保持停用。选择**卸载插件**会停止插件、撤销授权并保留设置。重装时勾选复用设置可恢复旧配置，未勾选时会替换为默认值。

更新本地插件时，选择相同 ID 的 ZIP，核对发布者、版本、能力和所需权限，再为新包单独授权。即使插件已停用，确认后也会试运行。握手成功后切换版本，保留设置和启停状态。试运行失败时保留旧版本，仅在原先已启用且授权仍有效时恢复运行。回退无法撤销原生插件对外部文件或系统的修改。

在**插件 → 插件仓库**中输入可信来源提供的公开 HTTPS 索引地址，读取目录并搜索插件。点击**下载并检查**，核对来源和权限后再确认安装或替换。详见[仓库使用与发布说明](docs/plugin-repositories.md)。

[Loopback Eye 示例](examples/loopback/README.md)演示了如何打包、安装和测试受限插件。它接收本机 UDP 数据并生成左眼睁开度，无需连接设备。

在“插件”页点击**插件设置**即可编辑支持[声明式表单](docs/plugin-forms.md)的插件。停用时也可以编辑，无需授予运行权限。修改 Steam Link 或 PICO Connect 的 UDP 监听端口并保存后，请检查设备状态。端口被占用时，驱动可能无法应用新值。


1. 在 PowerShell 中运行 `./build/build-desktop.ps1` 构建桌面应用。生成的程序位于 `build/bin/vrcft-go2.exe`，内置插件位于 `build/bin/plugins/`。运行 `./build/release-windows.ps1` 可一次生成[四种 Windows x64 发布产物](build/README.md#windows-x64-release)，输出到 `build/bin/release/`。
2. 打开**概览 → 设备设置**，选择 Steam Link 或 PICO Connect，核对端口并按提示检查设备。确认权限并启用后，点击**测试输入**即可在未启动 VRChat 时检查新帧。关闭弹窗会结束测试，插件保持启用。在“设置”中检查 Avatar OSC 目录，必要时指定备用 Avatar 配置。
3. 如使用 Steam Link，请在 Steam Link / SteamVR 中开启眼部、面部追踪共享及 OSC 输出，将输出端口设为插件的 `listenPort`（默认 `9015`），然后在“插件”页启用 **Steam Link**。具体操作见 [Steam Link 设置说明](plugins/steamlink/README.md)。
4. 打开 VRChat，在“概览”查看当前 Avatar、插件活动状态和 OSC 目标。如果追踪数据没有到达 Avatar，可在“诊断”中检查启动状态与近期日志。

Steam Link 插件实现的是已有文档描述的 OSC 配置。此前连接 Pico 4 Pro 的 Steam Link 生产测试已确认眼动追踪数据正确；该测试未验证表情及其他追踪参数。自动化测试使用合成数据包。详见[插件的适用范围](plugins/steamlink/README.md#input-evidence-and-limits)。

## 插件故障恢复

默认情况下，同一插件连续发生 5 次可重试的故障后，应用会暂停该插件的自动重启，并记住暂停状态。如果提示暂停状态保存失败，请在退出前停用该插件。排查文件和设置后，重新确认运行权限即可解除暂停。

在“插件”页点击**检查文件完整性**，可将当前文件与安装记录或发现插件时的目录快照进行比对。已授权插件校验失败时，应用会停止该插件并保留启用偏好。手动检查不会授予权限，也无法证明发布者身份。

关闭应用，在安装目录通过 PowerShell 运行 `.\vrcft-go2.exe --safe-mode`。本次启动会跳过无效的目录条目并暂停全部插件，保留原有启用偏好。可在“插件”页停用故障插件、撤销授权或卸载已安装的插件包。内置及开发目录的损坏文件需在原位置修复。下次正常启动时，仍启用且已授权的插件会恢复运行。

如果卸载时 Windows 仍占用文件，插件会保持停用并撤销授权。关闭占用文件的程序后点击**重试清理**，或重启应用自动重试。卸载会保留设置。

## 诊断与日志

Windows 上的脱敏 JSON 行日志保存在 `%APPDATA%\vrcft-go\logs\`。“诊断”页展示近期记录；即使追踪后端未能启动，也会保留启动故障信息。报告问题时可使用“复制诊断信息”。

## 项目文档

开发、架构与包检查详见[项目规范](docs/project/README.md)。已完成的里程碑和最后一次生成的状态报告保存在[项目完成归档](docs/project/archive/2026-12-09-project-completion/README.md)。
