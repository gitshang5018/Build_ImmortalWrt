# ImmortalWrt 固件复审（2026-12-01）

## 1. 复审范围与方法

- 仓库 HEAD：`36107e45e21e77722997a2d32efdcb3c0c356cb9`；工作区优化仍未提交。
- 基线：`26.11.25_00.58.54` 同批 5 个 Release、6 个机型。
- 不仅读取 Release manifest，还直接解包 Gehua、P2W、Arthur、Athena 的 sysupgrade squashfs，以及 x64 的 rootfs.tar.gz，读取 `usr/lib/opkg/status`、`info/*.control`、`info/*.list` 和实际文件大小。
- 为分析 x64 增长，另对比 `26.11.19_13.58.27_x64_immwrt` 的 rootfs。
- 本文中的 MiB 均为 1,048,576 字节；安装体积不等于最终 squashfs/sysupgrade 可减少的字节数。

## 2. 对上次结论的纠正

### 2.1 JDCloud 共享 manifest 不是每设备清单

Release 只有一个 376 行的 `immortalwrt-qualcommax-ipq60xx.manifest`，但实际 rootfs 为：

| 设备 | 实际包数 | 与共享清单的差异 |
|---|---:|---|
| Arthur (`jdcloud_re-ss-01`) | 376 | 减 `kmod-ath11k-pci`，加 `ipq-wifi-jdcloud_re-ss-01` |
| Athena (`jdcloud_re-cs-02`) | 379 | 加 `ipq-wifi-jdcloud_re-cs-02`、`luci-app-athena-led`、其中文翻译 |

因此，上次把 Athena 写成“376（共享 manifest）”并不准确。后续验收必须检查每台设备的 opkg 状态或镜像内容，不能只看目标级 manifest。

### 2.2 Arthur 的 PCIe 驱动原本就已排除

旧 Release 已满足：

- Arthur：无 `kmod-ath11k-pci`；
- Athena：有 `kmod-ath11k-pci`，Installed-Size 为 40,960 B。

原因是 Arthur 的 `DEVICE_PACKAGES` 已有 `-kmod-ath11k-pci`，不是本次 `y→m` 才实现。此次改为 `m` 的主要新增收益是把 QCN9074 固件移出共享 rootfs，同时让 PCIe 排除不再依赖每设备负包删除。

旧 Release 中两台都带 `ath11k-firmware-qcn9074-ddwrt`，实际 Installed-Size 为 **5,529,600 B（5.27 MiB）**。当前工作区让它只进入 Athena 的方向正确，但仍需新镜像验证。

### 2.3 SmartDNS 修复正确，但减重很小

- Arthur、Athena：`smartdns` Installed-Size 均为 **593,920 B（580 KiB）**。
- P2W：Installed-Size 为 **512,000 B（500 KiB）**。
- Gehua：本来就没有 SmartDNS。

关闭 `PACKAGE_luci-app-passwall_INCLUDE_SmartDNS` 能阻断 PassWall 在 ARM/AArch64 上的 `select PACKAGE_smartdns`；JDCloud/P2W 跳过两个替换源码克隆是安全的。Gehua 使用独立 compact profile，不能写成它也使用了 `proxy_lite.config`；相关注释已纠正。

## 3. 各机型真实内容基线

| 机型 | 实际包数 | rootfs 安装内容概况 | 代表性 sysupgrade / combined 镜像 |
|---|---:|---|---:|
| Arthur | 376 | Installed-Size 合计 277.62 MiB | 110,029,604 B |
| Athena | 379 | Installed-Size 合计 283.08 MiB | 111,668,004 B |
| Gehua | 233 | Installed-Size 合计 107.69 MiB | 31,654,972 B |
| P2W | 297 | Installed-Size 合计 237.77 MiB | 93,133,882 B |
| x64 | 549 | 包列表映射的常规文件合计 637.91 MiB | 249,594,679 B（gzip） |
| Wyse 3040 | 495 | 与 x64 使用同版本 x86_64 Docker/Node/Mihomo 包 | 245,027,499 B（gzip） |

### 3.1 Gehua：没有大额“纯垃圾文件”可删

最大的两个包为：

- `sing-box`：60.29 MiB；
- `mosdns`：17.65 MiB。

两者合计约占已映射常规文件的 74.5%。Gehua 不含 SmartDNS、Node、Docker、QCN9074、Xray、Mihomo、Lucky、EasyTier。当前镜像距离 `32448 KiB` 闸门只剩 **1,571,780 B（1.50 MiB）**，进一步明显减重只能考虑：

1. 更换或精简代理核心，属于功能/协议兼容性取舍；
2. 单独实验 SquashFS 块大小和 xz 参数，并实测 128MB 级设备的解压内存与启动/运行性能；
3. 小工具清理只能获得零星空间，不能解决根本问题。

不建议为释放空间盲删 OpenSSL、无线、防火墙或网络诊断依赖。

### 3.2 P2W：最大项不是 SmartDNS

主要常规文件占用：

| 包/文件 | 未压缩大小 |
|---|---:|
| `sing-box` | 53.02 MiB |
| `node` | 34.75 MiB |
| `xray-core` | 29.35 MiB |
| `v2ray-plugin` | 16.39 MiB |
| `mosdns` | 15.65 MiB |
| `easytier` | 15.31 MiB |
| `lucky` | 13.48 MiB |
| `v2ray-geosite` | 11.00 MiB |
| `geoview` | 7.79 MiB |
| `smartdns` | 约 0.47 MiB（常规文件映射） |

SmartDNS 修复值得保留，但只占很小一部分。进一步收益主要来自是否保留 UnblockNeteaseMusic、双代理核心、EasyTier/Lucky 等功能决策。

### 3.3 JDCloud：Node 比 QCN9074 更大

Arthur 的主要占用包括 `sing-box` 53.18 MiB、`node` 38.65 MiB、`xray-core` 28.66 MiB、`v2ray-plugin` 15.97 MiB、`easytier` 15.39 MiB、`mosdns` 15.01 MiB、`lucky` 13.66 MiB。QCN9074 固件为 5.26 MiB 常规文件映射。

Arthur 与 Athena 的反向依赖均确认：

- 只有 `luci-app-unblockneteasemusic` 依赖 `node`；
- `libstdcpp6` 和 `libcares` 在这条链上也只有 Node 使用。

所以 Node 不是系统、Quickfile 或 LuCI 的通用必需组件。

### 3.4 x64 / Wyse：Docker 中存在明确的非运行时工具

x64 rootfs 中：

- `containerd-stress`：**19.52 MiB**；
- 它由 `containerd` 包安装，不是独立运行时守护进程；
- OpenWrt packages 的 `Package/containerd/install` 明确把 `ctr, containerd, containerd-stress, containerd-shim-runc-v2` 一起安装；
- Docker 正常运行不需要压力测试程序 `containerd-stress`。

Wyse 与 x64 使用相同的 `containerd 2.2.2-r1` x86_64 包，因此是同一优化对象。排除该二进制属于低风险的安装内容裁剪，优先级高于删除诊断小包。

x64 的 Docker 主体（dockerd、docker、containerd、runc 等）约 215.36 MiB 未压缩；是否保留 Docker 是产品功能决策，不能与删除 `containerd-stress` 混为一谈。

## 4. x64 近期膨胀来源

对比 11 月 19 日与 11 月 25 日 Release：

| 指标 | 增量 |
|---|---:|
| 包列表映射的常规文件总量 | +37,240,778 B / +35.52 MiB |
| rootfs.tar.gz | +34,725,376 B / +33.12 MiB |
| squashfs combined-efi.img.gz | +34,336,026 B / +32.75 MiB |

逐包对比显示：

- 新增 `mihomo`：32.36 MiB，占常规文件总增量约 **91.1%**；
- 新增 `libunistring`：1.87 MiB；
- `libwebsockets-full23` 替换旧库并净增约 0.48 MiB；
- `ttyd` 增长约 0.43 MiB。

因此近期膨胀主因是 Mihomo 及其关联变化，不是内核或 `ROOTFS_PARTSIZE`。opkg 直接反向依赖中，`mihomo` 由 `luci-app-ssr-plus` 拉入；OpenClash 脚本是否还直接引用该核心，需要单独检查，不能直接卸载。

## 5. 重新排序后的优化建议

| 优先级 | 项目 | 未压缩量级 | 功能影响 | 建议 |
|---|---|---:|---|---|
| P0 | Arthur 排除 QCN9074，Athena 保留 | 5.27 MiB | 无，硬件不匹配 | 保留当前修复，新镜像验证 |
| P0 | JDCloud/P2W 排除 SmartDNS | 每台约 0.5 MiB | 无，当前只使用 MosDNS | 保留当前修复 |
| P0 | x64/Wyse 不安装 `containerd-stress` | 每台 19.52 MiB | 不影响 Docker 正常运行 | 下一项可直接实现的安全裁剪 |
| P1 | 非 x64 机型关闭 UnblockNeteaseMusic + Node | P2W 约 34.95 MiB；JDCloud 每台约 40.91 MiB | 删除网易云解锁功能 | 需明确功能取舍，不能自动归为垃圾 |
| P1 | x64/Wyse 关闭 UnblockNeteaseMusic + Node | 每台约 39.46 MiB | 同上 | 按实际使用决定 |
| P1 | x64/Wyse 评审 Mihomo | 32.36 MiB，加关联依赖 | 影响 SSR-Plus/Mihomo 核心，可能影响 OpenClash | 先核查脚本引用再决定 |
| P2 | 双代理核心、EasyTier、Lucky、完整 Docker | 数十至数百 MiB | 明显功能变化 | 只做设备级 profile，不做全局删除 |
| P2 | Gehua 压缩参数实验 | 待实测 | 不改变包功能，但影响内存/性能 | 独立构建与硬件测试 |

## 6. 当前工作区改动的处置

- **保留**：SmartDNS 依赖关闭与源码克隆跳过、QCN9074/PCIe 按设备分发、产物非空与设备名校验、缓存隔离、上传失败闸门、回归测试。
- **进一步收敛作用域**：两个 `=m` 只保留在 JDCloud 专用配置；共享 `nss.config` 不再覆盖它们，避免未来新增 ipq60xx/ipq807x PCIe 机型被意外漏装。
- **已纠正表述**：Athena 实际包数、Arthur PCIe 排除的因果、Gehua 不使用 `proxy_lite.config` 的注释。
- **不再宣称**：共享 manifest 能证明每设备内容；SmartDNS 是主要减重项；Arthur 的 PCIe 排除完全由本次 `m` 改动产生。
- **仍需构建验收**：`make defconfig` 后应断言两个无线包为 `m`、SmartDNS 与 `INCLUDE_SmartDNS` 未设置；新镜像中 Arthur 不含 QCN9074/PCIe，Athena 两者均存在，JDCloud/P2W 不含 SmartDNS。

## 7. 验证边界

本次完成的是对旧 Release 真实 rootfs 的静态解包与逐包分析，以及当前源码/Makefile/Kconfig 语义复核；没有在本机执行完整 OpenWrt 编译，也没有生成包含工作区改动的新固件。所有“可减少大小”均以未压缩安装内容表示，最终镜像收益必须以下一次 Linux 构建为准。
