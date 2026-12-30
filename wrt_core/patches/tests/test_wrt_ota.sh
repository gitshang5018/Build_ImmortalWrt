#!/usr/bin/env bash
# wrt-ota: tag 筛选 / 资产匹配 / 版本比较 (假 API 响应, 不联网)
set -euo pipefail
cd "$(dirname "$0")/../../.."
SCRIPT=package/services/wrt-ota/files/wrt-update
sh -n "$SCRIPT"
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT

cat > "$TMP/list.json" <<'EOF'
[{"tag_name": "aerowrt-20261229_194206"}, {"tag_name": "26.12.30_10.00.00_jdcloud_ipq60xx_immwrt"}, {"tag_name": "26.12.29_15.50.37_jdcloud_ipq60xx_immwrt"}]
EOF
cat > "$TMP/rel.json" <<'EOF'
{"tag_name": "26.12.30_10.00.00_jdcloud_ipq60xx_immwrt", "assets": [
{"name": "immortalwrt-qualcommax-ipq60xx-jdcloud_re-cs-02-squashfs-sysupgrade.bin", "size": 111, "browser_download_url": "https://github.com/x/y/releases/download/t/cs.bin"},
{"name": "immortalwrt-qualcommax-ipq60xx-jdcloud_re-ss-01-squashfs-sysupgrade.bin", "size": 222, "browser_download_url": "https://github.com/x/y/releases/download/t/ss.bin"},
{"name": "sha256sums", "size": 99, "browser_download_url": "https://github.com/x/y/releases/download/t/sha256sums"}]}
EOF
printf 'WRT_MODEL="jdcloud_ipq60xx_immwrt"\nWRT_BUILD_DATE="26.12.29_15.50.37"\n' > "$TMP/wrt-release"
echo "jdcloud,re-ss-01" > "$TMP/board"

out=$(WRT_RELEASE_FILE="$TMP/wrt-release" WRT_BOARD_FILE="$TMP/board" \
  WRT_OTA_LIST_FILE="$TMP/list.json" WRT_OTA_RELEASE_JSON="$TMP/rel.json" \
  WRT_OTA_DIR="$TMP/work" sh "$SCRIPT" check)
grep -q "latest_tag=26.12.30_10.00.00_jdcloud_ipq60xx_immwrt" <<<"$out"
grep -q "asset=.*jdcloud_re-ss-01.*sysupgrade" <<<"$out"
grep -q "update_available=1" <<<"$out"

# 已是最新: 当前日期等于最新 tag 日期
printf 'WRT_MODEL="jdcloud_ipq60xx_immwrt"\nWRT_BUILD_DATE="26.12.30_10.00.00"\n' > "$TMP/wrt-release"
out=$(WRT_RELEASE_FILE="$TMP/wrt-release" WRT_BOARD_FILE="$TMP/board" \
  WRT_OTA_LIST_FILE="$TMP/list.json" WRT_OTA_RELEASE_JSON="$TMP/rel.json" \
  WRT_OTA_DIR="$TMP/work" sh "$SCRIPT" check)
grep -q "update_available=0" <<<"$out"

# 无 wrt-release 时 board_name 兜底映射
echo "askey,sbe1v1k" > "$TMP/board"
out=$(WRT_RELEASE_FILE="$TMP/none" WRT_BOARD_FILE="$TMP/board" sh "$SCRIPT" info)
grep -q "model=sbe1v1k_immwrt" <<<"$out"

# 所有固件带 wrt-ota: compile_base + gehua 单独
grep -q "^CONFIG_PACKAGE_wrt-ota=y" wrt_core/deconfig/compile_base.config
grep -q "^CONFIG_PACKAGE_wrt-ota=y" wrt_core/deconfig/gehua_ghl-r-001_immwrt.config
# release 发布 sha256sums + sbe1v1k 型号
grep -q "sha256sums" .github/workflows/release_wrt.yml
grep -q "sbe1v1k_immwrt" .github/workflows/release_wrt.yml
echo "PASS test_wrt_ota"
