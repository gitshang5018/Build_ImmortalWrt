#!/usr/bin/env bash
set -e

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd)
cd "$REPO_ROOT"

fail() { echo "FAIL: $*" >&2; exit 1; }

LITE=wrt_core/deconfig/proxy_lite.config

echo "=== 轻量 DNS 配置必须关闭 PassWall 的 SmartDNS 默认选择 ==="
grep -Fq '# CONFIG_PACKAGE_luci-app-passwall_INCLUDE_SmartDNS is not set' "$LITE" \
    || fail "PassWall INCLUDE_SmartDNS 默认 y 会重新 select smartdns"
grep -Fq '# CONFIG_PACKAGE_smartdns is not set' "$LITE" \
    || fail "轻量配置仍应显式保留 smartdns=n"

echo "=== 轻量机型不得再克隆无用的 SmartDNS 源码 ==="
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT
source wrt_core/modules/general.sh
source wrt_core/modules/packages.sh

for dev in jdcloud_ipq60xx_immwrt p2w_r619ac-128m_immwrt; do
    if (
        BUILD_DEVICE="$dev"
        BUILD_DIR="$TMP_DIR/$dev"
        mkdir -p "$BUILD_DIR"
        git() { echo "unexpected network clone" >&2; return 1; }
        update_smartdns >/dev/null 2>&1
    ); then
        echo "  ok: $dev"
    else
        fail "$dev 仍进入 update_smartdns 的源码同步路径"
    fi
done

echo "=== QCN9074/PCIe 的设备级 =m 不得被共享 NSS 片段覆盖 ==="
JD=wrt_core/deconfig/jdcloud_ipq60xx_immwrt.config
NSS=wrt_core/deconfig/nss.config
for symbol in CONFIG_PACKAGE_ath11k-firmware-qcn9074-ddwrt CONFIG_PACKAGE_kmod-ath11k-pci; do
    grep -Fxq "$symbol=m" "$JD" \
        || fail "$JD 未把 $symbol 设为按设备装入"
    if grep -Eq "^($symbol=|# $symbol is not set)" "$NSS"; then
        fail "共享 NSS 片段不应覆盖未来 ipq60xx/ipq807x 设备的 $symbol"
    fi
done
grep -Fq 'DEVICE_jdcloud_re-cs-02="ipq-wifi-jdcloud_re-cs-02 ath11k-firmware-qcn9074-ddwrt kmod-ath11k-pci ' "$JD" \
    || fail "Athena per-device 列表缺少 QCN9074/PCIe"
grep -Fq 'DEVICE_jdcloud_re-ss-01="ipq-wifi-jdcloud_re-ss-01 ath11k-firmware-ipq6018-ddwrt -kmod-ath11k-pci ' "$JD" \
    || fail "Arthur per-device 列表未排除 PCIe 驱动"
grep -Fxq 'CONFIG_PACKAGE_kmod-ath11k-ahb=y' wrt_core/deconfig/nss.config \
    || fail "集成无线所需 AHB 驱动不应被误删"


echo "=== nss.config 只能包含上游新 NSS 架构实际存在的符号 ==="
# 旧 qca-nss-drv 架构的符号在 VIKINGYFY/immortalwrt 中已不存在, 会被 defconfig 静默丢弃
for legacy in kmod-qca-nss-drv kmod-qca-mcs KERNEL_SKB_RECYCLER; do
    ! grep -Eq "^CONFIG_[^=]*${legacy}[^=]*=" "$NSS" || fail "nss.config 仍包含上游已移除的 $legacy 符号"
done
grep -Fxq 'CONFIG_PACKAGE_kmod-nss-wifi-drv=y' "$NSS" || fail "nss.config 缺少 kmod-nss-wifi-drv"
grep -Fxq 'CONFIG_ATH11K_NSS_WIFI=y' "$NSS" || fail "nss.config 缺少 ATH11K_NSS_WIFI"

echo "=== 不得再用旧提交的 ath11k-firmware Makefile 覆盖上游 (固件降级) ==="
! grep -q 'update_ath11k_fw' wrt_core/update.sh wrt_core/modules/system.sh || fail "update_ath11k_fw 仍被调用/定义"

echo "=== defconfig 后丢失 =y 选项时只警告、不中断 ==="
(
    log_info() { echo "INFO $1"; }
    log_warn() { echo "WARN $1"; }
    eval "$(sed -n '/^snapshot_requested_symbols()/,/^}/p; /^warn_dropped_symbols()/,/^}/p' build.sh)"
    set -e
    printf 'CONFIG_A=y\nCONFIG_PACKAGE_kmod-qca-mcs=y\n# CONFIG_C is not set\n' > "$TMP_DIR/pre.config"
    snapshot_requested_symbols "$TMP_DIR/pre.config" "$TMP_DIR/req"
    printf 'CONFIG_A=y\nCONFIG_D=y\n' > "$TMP_DIR/post.config"
    out=$(GITHUB_ACTIONS= warn_dropped_symbols "$TMP_DIR/req" "$TMP_DIR/post.config")
    echo "$out" | grep -q 'CONFIG_PACKAGE_kmod-qca-mcs' || { echo "未报告丢失的符号" >&2; exit 1; }
    ! echo "$out" | grep -q 'CONFIG_A$' || { echo "误报仍存在的符号" >&2; exit 1; }
    printf 'CONFIG_A=y\nCONFIG_PACKAGE_kmod-qca-mcs=y\n' > "$TMP_DIR/post.config"
    warn_dropped_symbols "$TMP_DIR/req" "$TMP_DIR/post.config" | grep -q '校验通过' || { echo "无丢失时应提示通过" >&2; exit 1; }
) || fail "build.sh defconfig 校验逻辑异常"

echo "=== change_cpuusage 不得覆盖上游自带的 /sbin/cpuusage ==="
(
    source wrt_core/modules/system.sh
    BUILD_DIR="$TMP_DIR/cpuusage"
    BASE_PATH="$REPO_ROOT/wrt_core"
    mkdir -p "$BUILD_DIR/target/linux/qualcommax/base-files/sbin"
    echo "UPSTREAM" > "$BUILD_DIR/target/linux/qualcommax/base-files/sbin/cpuusage"
    change_cpuusage >/dev/null
    [ "$(cat "$BUILD_DIR/target/linux/qualcommax/base-files/sbin/cpuusage")" = "UPSTREAM" ] || exit 1
    rm -f "$BUILD_DIR/target/linux/qualcommax/base-files/sbin/cpuusage"
    change_cpuusage >/dev/null
    cmp -s "$BUILD_DIR/target/linux/qualcommax/base-files/sbin/cpuusage" wrt_core/patches/cpuusage || exit 1
) || fail "change_cpuusage 覆盖了上游 cpuusage, 或上游缺失时未安装仓库版"

echo "PASS: test_config_profiles"
