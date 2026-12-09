#!/bin/bash
set -e

# 显式指定 /tmp: Git Bash 的默认临时目录是 Windows 风格路径
TMP_DIR=$(mktemp -d /tmp/wb-affinity-test.XXXXXX 2>/dev/null) || TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

mkdir -p "$TMP_DIR/irq"

# 构造真实风格的 /proc/interrupts：QCN9074 数据面为 DP_EXT_IRQ，ce0 为控制面。
# ath11k_pci 是 threaded NAPI 名称，不是 pcic.c request_irq() 注册的数据 IRQ 名。
cat > "$TMP_DIR/interrupts" <<'EOF'
           CPU0       CPU1       CPU2       CPU3
 12:       1000          0          0          0     GICv3  39 Level     arch_timer
 45:          0        500          0          0     PCI-MSI 524288-edge      DP_EXT_IRQ
 46:          0          0        500          0     PCI-MSI 524289-edge      DP_EXT_IRQ
 47:          0          0          0        500     PCI-MSI 524290-edge      DP_EXT_IRQ
 48:          0          0          0          0     PCI-MSI 524291-edge      DP_EXT_IRQ
 49:          0          0          0          0     PCI-MSI 524292-edge      ce0
 60:        100          0          0          0     GICv3 100 Level     edma_txcmpl0
 61:        100          0          0          0     GICv3 101 Level     edma_rxfill0
 62:        100          0          0          0     GICv3 102 Level     edma_rxdesc0
 63:          0        100          0          0     GICv3 103 Level     edma_txcmpl1
 64:          0        100          0          0     GICv3 104 Level     edma_rxfill1
 65:          0        100          0          0     GICv3 105 Level     edma_rxdesc1
 66:          0          0          0          0     GICv3 106 Level     edma_misc
EOF
# 以上 EDMA 名称与上游 qca_edma.c 一致 (带队列号), 驱动已把同一队列三个 IRQ 绑在同一 CPU。

for irq in 12 45 46 47 48 49 60 61 62 63 64 65 66; do
	mkdir -p "$TMP_DIR/irq/$irq"
	echo 1 > "$TMP_DIR/irq/$irq/smp_affinity"
done

echo "=== 测试 1: QCN9074 DP_EXT_IRQ 向量在 CPU0/CPU1 间交替 ==="
INTERRUPTS_FILE="$TMP_DIR/interrupts" PROC_IRQ_DIR="$TMP_DIR/irq" bash -c '
	. wrt_core/patches/smp_affinity
	enable_log=false
	enable_affinity
'

read_mask() {
	tr -d ' \n' < "$TMP_DIR/irq/$1/smp_affinity"
}

[ "$(read_mask 45)" = "1" ] || { echo "FAIL: 第 1 个 DP_EXT_IRQ 向量应绑 CPU0 (掩码 1), 实际 $(read_mask 45)"; exit 1; }
[ "$(read_mask 46)" = "2" ] || { echo "FAIL: 第 2 个 DP_EXT_IRQ 向量应绑 CPU1 (掩码 2), 实际 $(read_mask 46)"; exit 1; }
[ "$(read_mask 47)" = "1" ] || { echo "FAIL: 第 3 个 DP_EXT_IRQ 向量应轮转回 CPU0, 实际 $(read_mask 47)"; exit 1; }
[ "$(read_mask 48)" = "2" ] || { echo "FAIL: 第 4 个 DP_EXT_IRQ 向量应绑 CPU1, 实际 $(read_mask 48)"; exit 1; }
[ "$(read_mask 49)" = "1" ] || { echo "FAIL: ce0 控制中断不应被数据面规则改写, 实际 $(read_mask 49)"; exit 1; }

echo "=== 测试 2: 有线 EDMA 保留驱动按队列的绑核, 脚本不得改写 ==="
for irq in 60 61 62 63 64 65 66; do
    [ "$(read_mask $irq)" = "1" ] || { echo "FAIL: EDMA IRQ $irq 应保持驱动默认亲和性 (不得拆开同队列 IRQ), 实际 $(read_mask $irq)"; exit 1; }
done
[ "$(read_mask 12)" = "1" ] || { echo "FAIL: 无关中断不应被改写, 实际 $(read_mask 12)"; exit 1; }

echo "=== 测试 3: 无 PCIe 无线网卡时静默跳过 (如 AX1800 Pro 亚瑟) ==="
grep -vE "DP_EXT_IRQ|ath11k_pci|ce[0-9]" "$TMP_DIR/interrupts" > "$TMP_DIR/interrupts_no_pci"
echo 1 > "$TMP_DIR/irq/45/smp_affinity"
INTERRUPTS_FILE="$TMP_DIR/interrupts_no_pci" PROC_IRQ_DIR="$TMP_DIR/irq" bash -c '
	. wrt_core/patches/smp_affinity
	enable_log=false
	enable_affinity
' || { echo "FAIL: 无 ath11k_pci 时脚本不应报错退出"; exit 1; }
[ "$(read_mask 45)" = "1" ] || { echo "FAIL: 无匹配时不应写入任何 smp_affinity"; exit 1; }

echo "=== 测试 4: NSS offload 模式 (sysfs 读出 Y) 下不得重排剩余 DP 状态/监控 IRQ ==="
# bool 型 module_param 在 sysfs 中为 Y/N
echo Y > "$TMP_DIR/nss_offload"
for irq in 45 46 47 48; do echo 1 > "$TMP_DIR/irq/$irq/smp_affinity"; done
INTERRUPTS_FILE="$TMP_DIR/interrupts" PROC_IRQ_DIR="$TMP_DIR/irq" \
    ATH11K_NSS_OFFLOAD_FILE="$TMP_DIR/nss_offload" bash -c '
    . wrt_core/patches/smp_affinity
    enable_log=false
    enable_affinity
'
for irq in 45 46 47 48; do
    [ "$(read_mask $irq)" = "1" ] || { echo "FAIL: NSS 模式下 DP IRQ $irq 应保持驱动默认, 实际 $(read_mask $irq)"; exit 1; }
done

echo "=== 测试 5: 显式 host 模式 (sysfs 读出 N, 兼容 0) 启用 DP 双核交替 ==="
for host_val in N 0; do
    echo "$host_val" > "$TMP_DIR/nss_offload"
    for irq in 45 46 47 48; do echo 1 > "$TMP_DIR/irq/$irq/smp_affinity"; done
    INTERRUPTS_FILE="$TMP_DIR/interrupts" PROC_IRQ_DIR="$TMP_DIR/irq" \
        ATH11K_NSS_OFFLOAD_FILE="$TMP_DIR/nss_offload" bash -c '
        . wrt_core/patches/smp_affinity
        enable_log=false
        enable_affinity
    '
    [ "$(read_mask 46)" = "2" ] || { echo "FAIL: host 模式 (nss_offload=$host_val) 下第 2 个 DP IRQ 应绑 CPU1"; exit 1; }
    [ "$(read_mask 48)" = "2" ] || { echo "FAIL: host 模式 (nss_offload=$host_val) 下第 4 个 DP IRQ 应绑 CPU1"; exit 1; }
done

echo "PASS: test_smp_affinity (QCN9074 NSS/host 分流与有线绑核隔离验证通过)"
