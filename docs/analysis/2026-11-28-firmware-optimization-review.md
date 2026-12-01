# ImmortalWrt 固件优化与审计（2026-11-28）

> **2026-12-01 复审更新：** Athena 实际 rootfs 为 379 包，Arthur 为 376 包；Release 的 376 行目标级 manifest 不是每设备清单。Arthur 原本已排除 PCIe 驱动，本次主要移出其 5.27 MiB QCN9074 固件。最新逐包数据与重新排序后的建议见 [2026-12-01-firmware-reanalysis.md](2026-12-01-firmware-reanalysis.md)。

## 1. 更新结果

- 仓库已从 `25e4b5f` fast-forward 到 `36107e4`（`origin/main`）。
- 本次更新将 `UPSTREAM_VERSION` 推进到 ImmortalWrt `73bc086a62f951d96e5d7404f04c4d73e141cad2`。
- 未提交、未推送本地优化改动。

## 2. 最新 Release 基线

数据来自 `26.11.25_00.58.54_*` Release 的实际资产与 packages manifest，不是根据配置估算。

| 机型 | manifest 包数 | 代表性可刷写产物 | 实际大小 |
|---|---:|---|---:|
| JDCloud Athena (`re-cs-02`) | 376（共享 manifest） | sysupgrade | 111,668,004 B / 106.49 MiB |
| JDCloud Arthur (`re-ss-01`) | 376（共享 manifest） | sysupgrade | 110,029,604 B / 104.93 MiB |
| Gehua GHL-R-001 | 233 | sysupgrade | 31,654,972 B / 30.19 MiB |
| P2W R619AC | 297 | sysupgrade | 93,133,882 B / 88.82 MiB |
| Dell Wyse 3040 | 495 | squashfs combined-efi | 245,027,499 B / 233.68 MiB |
| 通用 x64 | 549 | squashfs combined-efi | 249,594,679 B / 238.03 MiB |

Gehua 的 `32448 KiB` 上限为 `33,226,752` 字节，当前余量只有 **1,571,780 字节（约 1.50 MiB）**，应继续保留硬尺寸闸门。

## 3. 已落地的优化

### 3.1 轻量机型真正移除 SmartDNS

涉及：

- `wrt_core/deconfig/proxy_lite.config`
- `wrt_core/modules/packages.sh`

基线 manifest 证明 JDCloud 与 P2W 即使声明了 `CONFIG_PACKAGE_smartdns=n`，镜像仍包含 `smartdns - 48.5-r1`。根因是 PassWall 的 `PACKAGE_luci-app-passwall_INCLUDE_SmartDNS` 在 ARM/AArch64 上默认 `y`，并通过 `select PACKAGE_smartdns` 重新选中它。

本次显式关闭 `INCLUDE_SmartDNS`，同时让 JDCloud/P2W 跳过两个无用 SmartDNS 源码克隆。MosDNS 与 PassWall 主功能不变。

### 3.2 QCN9074/PCIe 按设备分发

涉及：

- `wrt_core/deconfig/nss.config`（后续复审已移除设备专用 `=m` 覆盖）
- `wrt_core/deconfig/jdcloud_ipq60xx_immwrt.config`

`ath11k-firmware-qcn9074-ddwrt` 与 `kmod-ath11k-pci` 改为 `m`：只构建 ipk，由 Athena 的 `DEVICE_PACKAGES` 显式装入；Arthur 继续使用集成 AHB 无线并排除 PCIe 驱动。

该改动保留 Athena 的 QCN9074 功能，避免 Arthur 携带无用 PCIe 固件。预计减少约 6 MiB 未压缩固件内容，最终镜像降幅需下一次构建实测。未采纳“删除 AHB”的建议，因为 IPQ60xx 集成无线仍需要它。

### 3.3 固件产物硬校验

涉及：

- `build.sh`
- `wrt_core/modules/general.sh`

新增 `verify_firmware_artifacts`：

- x64/Wyse 必须有 `combined-efi.img.gz`，只生成 `kernel.bin` 不再视为成功；
- JDCloud 按设备名分别确认 Arthur (`re-ss-01`) 与 Athena (`re-cs-02`) 的 sysupgrade，不能用两个同机型文件凑数；
- Gehua/P2W 必须有 sysupgrade；
- 所有机型必须有非空 packages manifest，且所有可刷写镜像必须非空；
- Build WRT 上传步骤增加 `if-no-files-found: error`。

### 3.4 CI 缓存与自动触发可靠性

涉及：

- `.github/workflows/build_wrt.yml`
- `.github/workflows/release_wrt.yml`
- `.github/workflows/check-upstream.yml`

缓存键和清理前缀加入机型，避免 Release matrix 中不同机型共享、恢复并删除同一组缓存。上游触发改用 `gh api`，网络/API 失败会中止步骤，不再被 `|| echo` 转为成功。

### 3.5 回归测试接入 CI

新增：

- `.github/workflows/test_wrt.yml`
- `wrt_core/patches/tests/run_core.sh`
- `test_config_profiles.sh`
- `test_artifacts.sh`
- `test_workflows.sh`

Build WRT 与 Release WRT 在昂贵编译前先跑同一套测试。Docker 测试改在临时源码目录运行，不再向仓库根目录泄漏 `bundles/`。

## 4. 验证结果

执行：

```bash
bash wrt_core/patches/tests/run_core.sh
uvx --from actionlint-py actionlint .github/workflows/*.yml
for f in build.sh wrt_core/update.sh wrt_core/modules/*.sh wrt_core/patches/tests/*.sh; do
  bash -n "$f" || exit
done
git diff --check
```

结果：

- **9/9 核心回归测试通过**；
- **actionlint 通过**；
- 所有相关 shell 文件语法检查通过；
- `git diff --check` 通过；
- 新增行安全扫描未发现硬编码凭证或危险执行模式；
- 测试后无 `bundles/` 残留。

## 5. 后续优化候选（本次未擅自改变功能）

1. **构建可重复性**：`UPSTREAM_VERSION` 目前只用于更新检测，没有作为官方源码的 `COMMIT_HASH` 传入构建；Release 标记的源码版本与实际克隆 HEAD 可能不同。建议分源码记录并锁定提交。
2. **Gehua 余量**：仅约 1.50 MiB。MosDNS/代理核心替换能显著减重，但会改变功能，需单独决策。
3. **P2W 双代理核心**：同时包含 Xray 与 sing-box。二选一可明显降低镜像和内存占用，但影响协议兼容性。
4. **x64/Wyse 功能重叠**：PassWall、SSR-Plus、OpenClash 以及 MosDNS/SmartDNS/AdGuardHome 并存；Lucky、EasyTier 位于通用配置。是否精简取决于实际使用需求。
5. **x64/Wyse 分区**：`ROOTFS_PARTSIZE=768` 使裸分区固定为 768 MiB。降到 256 MiB 可减少裸镜像体积，但会缩小初始 rootfs，不能当作无风险优化。
6. **生产配置卫生**：`CONFIG_BUSYBOX_CONFIG_TELNET=y` 与诊断/跑分包可再评审；`CONFIG_DEVEL=y` 目前与 ccache 配置相关，不建议仅为“精简”直接删除。

## 6. 验证边界

当前主机是 Windows，未发现可用 WSL Linux 发行版，因此本次没有执行完整 OpenWrt 编译，也没有生成新的固件二进制。所有已声明的测试均为真实本地执行结果；SmartDNS 移除与 Arthur 减重的最终字节数，需要下一次 Linux CI 构建后用 `.config`、per-device rootfs manifest 和镜像大小复核。
