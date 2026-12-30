#!/usr/bin/env bash
set -e

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd)
cd "$REPO_ROOT"
source wrt_core/modules/general.sh

fail() { echo "FAIL: $*" >&2; exit 1; }
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

fill_files() {
    local file
    for file in "$@"; do printf 'fixture\n' > "$file"; done
}

expect_pass() {
    local name=$1 dev=$2 dir=$3
    verify_firmware_artifacts "$dev" "$dir" >/dev/null 2>&1 \
        || fail "$name 应通过但被拒绝"
    echo "  ok: $name"
}

expect_fail() {
    local name=$1 dev=$2 dir=$3
    if verify_firmware_artifacts "$dev" "$dir" >/dev/null 2>&1; then
        fail "$name 应被拒绝但通过了"
    fi
    echo "  ok: $name"
}

echo "=== x64 必须包含可启动 combined-efi 与 manifest ==="
mkdir -p "$TMP_DIR/x64-ok" "$TMP_DIR/x64-kernel-only"
touch "$TMP_DIR/x64-ok/immortalwrt-x86-64-generic-squashfs-combined-efi.img.gz" \
    "$TMP_DIR/x64-ok/immortalwrt-x86-64-generic.manifest"
fill_files "$TMP_DIR/x64-ok/"*
expect_pass "x64 完整产物" x64_immwrt "$TMP_DIR/x64-ok"
touch "$TMP_DIR/x64-kernel-only/immortalwrt-x86-64-generic-kernel.bin" \
    "$TMP_DIR/x64-kernel-only/immortalwrt-x86-64-generic.manifest"
fill_files "$TMP_DIR/x64-kernel-only/"*
expect_fail "只有 kernel.bin 不能发布" x64_immwrt "$TMP_DIR/x64-kernel-only"

echo "=== 空镜像或空 manifest 均不可发布 ==="
mkdir -p "$TMP_DIR/empty-image" "$TMP_DIR/empty-manifest"
touch "$TMP_DIR/empty-image/x86-squashfs-combined-efi.img.gz"
printf 'fixture manifest\n' > "$TMP_DIR/empty-image/x86.manifest"
expect_fail "空镜像" x64_immwrt "$TMP_DIR/empty-image"
printf 'fixture image\n' > "$TMP_DIR/empty-manifest/x86-squashfs-combined-efi.img.gz"
touch "$TMP_DIR/empty-manifest/x86.manifest"
expect_fail "空 manifest" x64_immwrt "$TMP_DIR/empty-manifest"

echo "=== JDCloud 多 profile 必须同时产出 Arthur 与 Athena ==="
mkdir -p "$TMP_DIR/jd-ok" "$TMP_DIR/jd-missing"
touch "$TMP_DIR/jd-ok/jdcloud_re-ss-01-squashfs-sysupgrade.bin" \
    "$TMP_DIR/jd-ok/jdcloud_re-cs-02-squashfs-sysupgrade.bin" \
    "$TMP_DIR/jd-ok/immortalwrt-qualcommax-ipq60xx.manifest"
fill_files "$TMP_DIR/jd-ok/"*
expect_pass "JDCloud 双机型完整产物" jdcloud_ipq60xx_immwrt "$TMP_DIR/jd-ok"
touch "$TMP_DIR/jd-missing/jdcloud_re-ss-01-squashfs-sysupgrade.bin" \
    "$TMP_DIR/jd-missing/immortalwrt-qualcommax-ipq60xx.manifest"
fill_files "$TMP_DIR/jd-missing/"*
expect_fail "JDCloud 缺一台设备镜像" jdcloud_ipq60xx_immwrt "$TMP_DIR/jd-missing"
mkdir -p "$TMP_DIR/jd-wrong-pair"
touch "$TMP_DIR/jd-wrong-pair/jdcloud_re-ss-01-squashfs-sysupgrade.bin" \
    "$TMP_DIR/jd-wrong-pair/jdcloud_re-ss-01-initramfs-sysupgrade.bin" \
    "$TMP_DIR/jd-wrong-pair/immortalwrt-qualcommax-ipq60xx.manifest"
fill_files "$TMP_DIR/jd-wrong-pair/"*
expect_fail "两个 Arthur 镜像不能冒充 Athena" jdcloud_ipq60xx_immwrt "$TMP_DIR/jd-wrong-pair"

echo "=== 其他设备必须有 sysupgrade 与 manifest ==="
mkdir -p "$TMP_DIR/gehua-ok" "$TMP_DIR/no-manifest"
touch "$TMP_DIR/gehua-ok/gehua_ghl-r-001-squashfs-sysupgrade.bin" \
    "$TMP_DIR/gehua-ok/immortalwrt-ramips-mt7621-gehua_ghl-r-001.manifest"
fill_files "$TMP_DIR/gehua-ok/"*
expect_pass "Gehua 完整产物" gehua_ghl-r-001_immwrt "$TMP_DIR/gehua-ok"
touch "$TMP_DIR/no-manifest/gehua_ghl-r-001-squashfs-sysupgrade.bin"
fill_files "$TMP_DIR/no-manifest/"*
expect_fail "缺 manifest" gehua_ghl-r-001_immwrt "$TMP_DIR/no-manifest"

expect_pass "JDCloud ppe-nss 双机型完整产物" jdcloud_ipq60xx_ppenss "$TMP_DIR/jd-ok"
expect_fail "JDCloud ppe-nss 缺一台设备镜像" jdcloud_ipq60xx_ppenss "$TMP_DIR/jd-missing"

echo "PASS: test_artifacts"
