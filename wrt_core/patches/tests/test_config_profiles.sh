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

echo "PASS: test_config_profiles"
