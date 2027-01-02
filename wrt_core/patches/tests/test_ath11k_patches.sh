#!/usr/bin/env bash
# ath11k 999-990~994 补丁按 NSS 补丁目录 (ath11k-nss / nss/ath11k / nss-wifi) 选择目标与版本
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd)
P="$REPO_ROOT/wrt_core/patches"
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

fail() { echo "FAIL: $*"; exit 1; }

F990=999-990-ath11k-set-group-keys-after-channel-switch.patch
F991=999-991-ath11k-set-country-again-after-firmware-recovery.patch
F992=999-992-ath11k-use-kmalloc-backed-skbs-for-rx-ring-buffers.patch
F993=999-993-ath11k-fix-the-tailroom-check-when-reassembling-rx-fragments.patch
F994=999-994-ath11k-allocate-rxdma-monitor-buffers-lazily.patch

for f in "$F990" "${F990%.patch}-legacy-nss.patch" "$F991" "$F992" "${F992%.patch}-ppenss.patch" "$F993" "$F994" "${F994%.patch}-ppenss.patch"; do
    [ -s "$P/$f" ] || fail "缺少补丁文件 $f"
done

run_fixes() {
    (
        BUILD_DIR="$1" BASE_PATH="$REPO_ROOT/wrt_core"
        # shellcheck disable=SC1091
        . "$REPO_ROOT/wrt_core/modules/system.sh" >/dev/null 2>&1
        add_ath11k_csa_group_keys_fix
        add_ath11k_recovery_country_fix
        add_ath11k_rx_skb_leak_fix
        add_ath11k_defrag_tailroom_fix
        add_ath11k_lazy_monitor_buffers
    ) >/dev/null 2>&1
}

mkbuild() {
    local b="$TMP_DIR/$1"; shift
    local d
    for d in "$@"; do mkdir -p "$b/package/kernel/mac80211/patches/$d"; done
    mkdir -p "$b/package/kernel/mac80211/patches/ath11k"
    echo "$b"
}

echo "=== VIKINGYFY owrt (ath11k-nss): 行为不变 ==="
b=$(mkbuild vik ath11k-nss)
run_fixes "$b"
d="$b/package/kernel/mac80211/patches/ath11k-nss"
cmp -s "$d/$F990" "$P/$F990" || fail "ath11k-nss 990 应为标准版"
cmp -s "$d/$F991" "$P/$F991" || fail "ath11k-nss 991"
cmp -s "$d/$F992" "$P/$F992" || fail "ath11k-nss 992 应为原版 (非 ppenss)"
cmp -s "$d/$F993" "$P/$F993" || fail "ath11k-nss 993"
cmp -s "$d/$F994" "$P/$F994" || fail "ath11k-nss 994 应为 bufs 表移植版 (非 ppenss)"

echo "=== 旧 VIKINGYFY (nss/ath11k): 行为不变 ==="
b=$(mkbuild legacy nss/ath11k)
run_fixes "$b"
d="$b/package/kernel/mac80211/patches/nss/ath11k"
cmp -s "$d/$F990" "$P/${F990%.patch}-legacy-nss.patch" || fail "nss/ath11k 990 应为 legacy 版"
cmp -s "$d/$F991" "$P/$F991" || fail "nss/ath11k 991"
[ ! -e "$d/$F992" ] || fail "nss/ath11k 不应打 992"
[ ! -e "$d/$F993" ] && [ ! -e "$d/$F994" ] || fail "nss/ath11k 不应打 993/994"

echo "=== openwrt-ppe-nss (nss-wifi) ==="
b=$(mkbuild ppenss nss-wifi)
run_fixes "$b"
d="$b/package/kernel/mac80211/patches/nss-wifi"
cmp -s "$d/$F990" "$P/$F990" || fail "nss-wifi 990 应复用标准版"
cmp -s "$d/$F991" "$P/$F991" || fail "nss-wifi 991 应复用标准版"
cmp -s "$d/$F992" "$P/${F992%.patch}-ppenss.patch" || fail "nss-wifi 992 应为 ppenss 版"
cmp -s "$d/$F993" "$P/$F993" || fail "nss-wifi 993 应复用标准版"
cmp -s "$d/$F994" "$P/${F994%.patch}-ppenss.patch" || fail "nss-wifi 994 应为 ppenss 版"
[ -z "$(ls "$b/package/kernel/mac80211/patches/ath11k")" ] || fail "不应写入 ath11k/"

echo "=== ath11k-nss 与 nss-wifi 并存时 ath11k-nss 优先 ==="
b=$(mkbuild both ath11k-nss nss-wifi)
run_fixes "$b"
[ -z "$(ls "$b/package/kernel/mac80211/patches/nss-wifi")" ] || fail "并存时不应写入 nss-wifi"
[ -e "$b/package/kernel/mac80211/patches/ath11k-nss/$F992" ] || fail "并存时应写入 ath11k-nss"

echo "=== 无 NSS 补丁目录: 全部跳过 ==="
b=$(mkbuild none)
run_fixes "$b"
[ -z "$(find "$b/package/kernel/mac80211/patches" -name '999-99*')" ] || fail "无 NSS 目录时不应安装"

echo "=== 上游已含: 跳过 ==="
b=$(mkbuild upstream nss-wifi)
for s in "set the group keys again after a channel switch" \
         "set the country again after a firmware recovery" \
         "do not register unchanged regulatory rules again" \
         "set the country before the APs of a restarted radio" \
         "use kmalloc-backed skbs for rx ring buffers" \
         "Fix the tailroom check when reassembling RX fragments" \
         "allocate RXDMA monitor buffers lazily"; do
    echo "Subject: [PATCH] wifi: ath11k: $s" >> "$b/package/kernel/mac80211/patches/ath11k/990-upstream.patch"
done
run_fixes "$b"
[ -z "$(ls "$b/package/kernel/mac80211/patches/nss-wifi")" ] || fail "上游已含时不应再装"

echo "PASS: test_ath11k_patches"
