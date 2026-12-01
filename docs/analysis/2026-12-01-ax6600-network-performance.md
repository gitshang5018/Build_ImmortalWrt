# AX6600 Athena 网络性能与上游复核（2026-12-01）

## 1. 最终结论

本次上游复核纠正了此前的两个判断：

1. `DP_EXT_IRQ` 确实是 ath11k/PCIe 的 DP 中断注册名，`ath11k_pci` 是 threaded NAPI 名称，不是 `request_irq()` 名称。
2. **不能再据此断言 QCN9074 在默认固件中是纯 CPU 数据路径。** NSS 代码明确支持 QCN9074，并会在 NSS 模式下跳过大部分 PCIe DP IRQ。

因此，最终正确策略是：

- 默认 `nss_offload=1`：不重排 DP_EXT_IRQ，保留 NSS/驱动默认路径；
- 显式 `nss_offload=0` 或非 NSS 构建：才把 DP_EXT_IRQ 按向量分配到 CPU0/CPU1；
- CE/MHI 控制中断始终不做额外修改。

这项修正是 NSS/host 两种模式的正确性修复，不能直接宣称为默认 NSS 固件带来吞吐提升。

## 2. 精确上游证据

### 2.1 构建实际使用 backports 7.2

`package/kernel/mac80211/Makefile` 指定：

- `PKG_SOURCE_VERSION:=7.2`；
- `PKG_SOURCE:=backports-7.2.tar.zst`；
- SHA256：`6ec76a4cb0988b5382b2fc5053610a56ada90b8ef6a5a4f2807cd433badb9454`。

已直接下载 `openwrt/backports` 的 `backports-v7.2` 源包，本地 `sha256sum` 与上述值完全一致，不是仅凭 Linux master 推测。

### 2.2 QCN9074 有 8 个 DP MSI 向量

精确源包 `drivers/net/wireless/ath/ath11k/pcic.c:78-87`：

```c
{
    .total_vectors = 16,
    .total_users = 3,
    .users = (struct ath11k_msi_user[]) {
        { .name = "MHI", .num_vectors = 3, .base_vector = 0 },
        { .name = "CE", .num_vectors = 5, .base_vector = 3 },
        { .name = "DP", .num_vectors = 8, .base_vector = 8 },
    },
    .hw_rev = ATH11K_HW_QCN9074_HW10,
},
```

### 2.3 DP 中断确实注册为 DP_EXT_IRQ

同一精确源包：

- `pcic.c:572`：`ath11k_pcic_ext_irq_config()`；
- `pcic.c:579-581`：取得 `"DP"` MSI 分配；
- `pcic.c:634-635`：

```c
ret = request_irq(irq, ath11k_pcic_ext_interrupt_handler,
                  irq_flags, "DP_EXT_IRQ", irq_grp);
```

- `pcic.c:710`：`ath11k_pcic_config_irq()` 调用 `ath11k_pcic_ext_irq_config()`；
- `pci.c:1123`：`ath11k_pci_probe()` 调用 `ath11k_pcic_config_irq()`。

所以 `/proc/interrupts` 中使用 `DP_EXT_IRQ` 匹配有完整调用链依据。

### 2.4 NSS 明确支持 QCN9074，不是只支持 AHB

`199-002-ath11k_nss-add-nss-driver-interface.patch:1769-1783`：

```c
case ATH11K_HW_QCN9074_HW10:
    return ATH11K_WIFILI_TARGET_TYPE_QCN9074;
```

并在补丁中定义：

```c
#define ATH11K_WIFILI_TARGET_TYPE_QCN9074 26
```

该补丁的 NSS 初始化使用 `ab->mem_pa`、SRNG 物理地址和 wifili 消息。`199-003` 又专门给 PCI 路径补上：

```c
ab->mem_pa = pci_resource_start(pdev, ATH11K_PCI_BAR_NUM);
```

这与“NSS 只有 AHB 支持”的说法相矛盾，旧文档中的相关判断必须废弃。

### 2.5 NSS 模式会跳过大部分 PCIe DP IRQ

`199-003-ath11k-add-nss-support.patch:1172-1186` 修改 `pcic.c`：

```c
/* tcl, reo, rx_err, wbm release, rxdma rings are offloaded to nss. */
if (ab->nss.enabled &&
    !(ab->hw_params.ring_mask->reo_status[i] ||
      ab->hw_params.ring_mask->rx_mon_status[i]))
    continue;
```

所以默认 NSS 模式下，不能把剩余的 DP_EXT_IRQ 全部解释成高吞吐 host RX/TX 数据面，也不应对它们套用 host 模式的双核交替策略。

### 2.6 ath11k_pci 是 NAPI 名称

`999-800-ath11k-Add-threaded-napi.patch:62-63`：

```c
snprintf(irq_grp->napi_ndev->name, sizeof(irq_grp->napi_ndev->name),
         "%s%d:%d", "ath11k_pci", devidx, i);
```

该补丁没有修改 `request_irq()` 的名称。已扫描该上游提交下全部 **336 个 mac80211 patch**，未发现把 DP_EXT_IRQ 改名为 ath11k_pci 的补丁。

## 3. 最终代码行为

`wrt_core/patches/smp_affinity` 现在读取：

```sh
/sys/module/ath11k/parameters/nss_offload
```

行为如下：

| 状态 | DP_EXT_IRQ 处理 |
|---|---|
| 文件不存在，表示非 NSS 构建/纯 host 环境 | CPU0/CPU1 交替 |
| `nss_offload=0` | CPU0/CPU1 交替 |
| `nss_offload=1` | 不修改，保留驱动/NSS 默认路径 |

CE/MHI 控制中断始终保留默认设置。EDMA、NSS queue、GRO/checksum 和上游 RPS/XPS 逻辑不变。

## 4. 回归证据

测试覆盖五种情况：

1. 无模块参数文件的 host 环境：DP IRQ 在 CPU0/1 交替；
2. EDMA 绑核不受无线规则影响；
3. 无 PCIe 无线设备时安全跳过；
4. `nss_offload=1`：所有 DP IRQ 保持原亲和性；
5. `nss_offload=0`：恢复 DP IRQ 双核交替。

新增 NSS 反例在修复前失败：IRQ46 期望保持掩码 `1`，实际被错误改成 `2`；加入 NSS 判断后通过。完整 **9/9** 核心回归、shell 语法与 `git diff --check` 均通过。

## 5. 默认 NSS 固件的真机验收

```sh
# 先确认模式；默认值决定应看到哪一种结果
cat /sys/module/ath11k/parameters/nss_offload

# 不要只检查 DP，重点确认 NSS/wifili 初始化是否成功
logread | grep -iE 'nss|wifili|pbuf'
dmesg | grep -iE 'nss|wifili' | tail -50
ls /sys/kernel/debug/qca-nss-drv/stats/ 2>/dev/null

# 若 nss_offload=0，DP 掩码才应交替为 1、2
for irq in $(awk '/DP_EXT_IRQ/ {sub(":", "", $1); print $1}' /proc/interrupts); do
    printf 'IRQ %s mask=' "$irq"
    cat "/proc/irq/$irq/smp_affinity"
done

# 若 nss_offload=1，应重点看 NSS 数据面统计和 CPU 状态
cat /proc/sys/dev/nss/rps/hash_bitmap 2>/dev/null
for f in /proc/sys/dev/nss/n2hcfg/*; do echo "$f = $(cat "$f")"; done
```

默认 NSS 模式下的吞吐归因应优先看 `wifili`、`n2h`、NSS queue、pbuf 和每核负载，而不是期待 DP_EXT_IRQ 增长。

## 6. 后续性能 A/B

- ATF `airtime_mode=2` 与 `0`：分别比较多终端公平与单客户端峰值。
- QCN/EDMA/NSS queue 的 CPU 分配：只有在实际中断计数和每核 softirq 显示热点时才调整。
- BSS Color/SR：按部署环境测试，不把空间复用当通用提速。
- pbuf/N2H：只有统计证明池耗尽或丢包才考虑增大。
- 后台服务：只处理实测运行中的 CPU 热点，不能用安装体积推断运行时开销。

## 7. 验证边界

本次完成了精确 backports 源包校验、完整 mac80211 补丁扫描、NSS/host 代码路径分析和本地回归；未生成新固件、未在 AX6600 实机测速。默认 NSS 模式的实际性能结论仍需真机 wifili/NSS 统计和吞吐测试确认。
