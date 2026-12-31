# 飞秋 Pro v0.1.5

## 在线更新

- Windows 和 macOS 优先从 Gitee 检查并下载更新。Gitee 正常时无需访问 GitHub。
- Gitee 检查超过 6 秒、附件缺失或验证失败时，自动尝试 GitHub。下载中断或连续 15 秒没有收到数据时，从备用源重新验证并下载同一版本。手动取消会停止下载。
- “设置 → 关于”新增 Gitee 和 GitHub 仓库入口。默认每 24 小时最多自动检查一次，可随时手动检查或关闭自动检查。

## 安装说明

已支持在线更新的旧客户端仍通过 GitHub 获取本版。如果无法连接或没有更新入口，请从发布页下载对应安装包，退出飞秋 Pro 后覆盖安装，保留本地数据。安装前请保存草稿并等待传输完成。

- Apple 芯片 Mac 请选择 FlyQPro-macos-arm64.dmg。
- Intel Mac 请选择 FlyQPro-macos-x86_64.dmg。
- Windows x64 请选择 FlyQPro-amd64-installer.exe。

在线更新会验证 Ed25519 清单签名、安装包大小和 SHA-256。macOS 版使用 ad hoc 签名，尚未经过 Apple 公证。Windows 版未做 Authenticode 签名。

## 验证范围

已在 Apple 芯片 Mac 上验证双源切换、图片复制与粘贴、聊天滚动、提示音和文件传输。Intel Mac 和 Windows x64 已完成构建，尚未在对应实机上验收。
