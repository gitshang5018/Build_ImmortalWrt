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

for dev in jdcloud_ipq60xx_immwrt jdcloud_ipq60xx_ppenss p2w_r619ac-128m_immwrt; do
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


echo "=== nss.config 只能包含上游 NSS 架构实际存在的符号 ==="
# VIKINGYFY/immortalwrt owrt 为 nss-wifi-drv 架构 (2026-12-28 核实); 旧 qca-nss-drv 符号已不存在, 会被 defconfig 静默丢弃
for gone in ATH11K_NSS_SUPPORT kmod-qca-nss-drv kmod-qca-nss-ecm KERNEL_SKB_RECYCLER; do
    ! grep -Eq "^CONFIG_[^=]*${gone}[^=]*=" "$NSS" || fail "nss.config 仍包含上游不存在的 $gone 符号"
done
grep -Fxq 'CONFIG_ATH11K_NSS_WIFI=y' "$NSS" || fail "nss.config 缺少 ATH11K_NSS_WIFI"
grep -Fxq 'CONFIG_PACKAGE_kmod-nss-wifi-drv=y' "$NSS" || fail "nss.config 缺少 kmod-nss-wifi-drv"
grep -Fxq 'REPO_BRANCH=owrt' wrt_core/compilecfg/jdcloud_ipq60xx_immwrt.ini || fail "京东云应跟踪 VIKINGYFY owrt 分支"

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

echo "=== opkg 相关处理只在 opkg 构建时执行 (APK 固件不装 24.10 opkg 源) ==="
(
    source wrt_core/modules/system.sh
    BASE_PATH="$REPO_ROOT/wrt_core"
    BUILD_DIR="$TMP_DIR/apk"
    mkdir -p "$BUILD_DIR/config" "$BUILD_DIR/package/emortal/default-settings/files"
    printf 'config USE_APK\n\tbool "Use APK"\n\tdefault y\n' > "$BUILD_DIR/config/Config-build.in"
    : > "$BUILD_DIR/package/emortal/default-settings/Makefile"
    : > "$BUILD_DIR/package/emortal/default-settings/files/99-default-settings"

    # 仓库 compile_base.config / 歌华链配置显式 CONFIG_USE_APK=n -> opkg 构建
    BUILD_DEVICE=jdcloud_ipq60xx_immwrt; ! build_uses_apk || { echo "jdcloud 应判定为 opkg" >&2; exit 1; }
    BUILD_DEVICE=gehua_ghl-r-001_immwrt; ! build_uses_apk || { echo "gehua 应判定为 opkg" >&2; exit 1; }
    # 未指定设备时取上游默认 (USE_APK default y)
    BUILD_DEVICE=; build_uses_apk || { echo "上游默认应判定为 APK" >&2; exit 1; }
    install_opkg_distfeeds >/dev/null
    [ ! -f "$BUILD_DIR/package/emortal/default-settings/files/99-distfeeds.conf" ] \
        || { echo "APK 构建不应安装 opkg distfeeds" >&2; exit 1; }
    fix_opkg_check >/dev/null
    [ ! -d "$BUILD_DIR/package/system/opkg" ] || { echo "APK 构建不应安装 opkg 补丁" >&2; exit 1; }
    # opkg 构建保持原行为
    BUILD_DEVICE=jdcloud_ipq60xx_immwrt
    install_opkg_distfeeds >/dev/null
    [ -f "$BUILD_DIR/package/emortal/default-settings/files/99-distfeeds.conf" ] \
        || { echo "opkg 构建应保持安装 distfeeds" >&2; exit 1; }
    # 上游没有 USE_APK 选项 -> 只能是 opkg
    : > "$BUILD_DIR/config/Config-build.in"; BUILD_DEVICE=
    ! build_uses_apk || { echo "无 USE_APK 选项时应判定为 opkg" >&2; exit 1; }
) || fail "opkg/APK 判定或跳过逻辑异常"

echo "=== shadowsocksr-libev gcc-15 修复 ==="
(
    source wrt_core/modules/system.sh
    BUILD_DIR="$TMP_DIR/ssr"; d="$BUILD_DIR/feeds/small8/shadowsocksr-libev"
    mkdir -p "$d/src/server"
    printf 'static sigjmp_buf jmpbuf;\nstatic void alarm_func()\n{\n}\n' > "$d/src/server/check.c"
    printf 'TARGET_CFLAGS += -flto\n' > "$d/Makefile"
    fix_shadowsocksr_libev_gcc15; fix_shadowsocksr_libev_gcc15
    grep -qx 'static void alarm_func(int sig)' "$d/src/server/check.c" || exit 1
    [ "$(grep -c 'Wno-error=incompatible-pointer-types' "$d/Makefile")" = 1 ]
) || fail "shadowsocksr-libev gcc-15 修复异常"

echo "=== update_geoip 下载失败只警告; clean_up 真正清空 logs ==="
(
    source wrt_core/modules/system.sh
    mkdir -p "$TMP_DIR/geo/bin" "$TMP_DIR/geo/b/package/v2ray-geodata"
    printf 'GEOIP_VER:=202512010000\n' > "$TMP_DIR/geo/b/package/v2ray-geodata/Makefile"
    printf '#!/bin/sh\nexit 4\n' > "$TMP_DIR/geo/bin/wget"; chmod +x "$TMP_DIR/geo/bin/wget"
    PATH="$TMP_DIR/geo/bin:$PATH"; BUILD_DIR="$TMP_DIR/geo/b"
    cp "$BUILD_DIR/package/v2ray-geodata/Makefile" "$TMP_DIR/geo/orig"
    update_geoip 2>"$TMP_DIR/geo/err" || exit 1
    grep -q "警告" "$TMP_DIR/geo/err" || exit 1
    cmp -s "$BUILD_DIR/package/v2ray-geodata/Makefile" "$TMP_DIR/geo/orig"
) || fail "wget 失败时 update_geoip 应只警告、继续构建且不改 Makefile"
(
    mkdir -p "$TMP_DIR/clean/logs/package"
    touch "$TMP_DIR/clean/logs/old.log" "$TMP_DIR/clean/logs/package/old.log"
    BUILD_DIR="$TMP_DIR/clean"
    clean_up >/dev/null 2>&1
    [ -d "$TMP_DIR/clean/logs" ] && [ -z "$(ls -A "$TMP_DIR/clean/logs")" ]
) || fail "clean_up 未清空 logs 目录内容"

echo "=== ppe-nss 型号: OpenWrt main 树符号与 nss feed 条件 ==="
PP=wrt_core/deconfig/jdcloud_ipq60xx_ppenss.config
grep -Fxq 'REPO_URL=https://github.com/JuliusBairaktaris/openwrt-ppe-nss.git' wrt_core/compilecfg/jdcloud_ipq60xx_ppenss.ini || fail "ppenss ini 源码不对"
grep -Fxq 'REPO_BRANCH=ppe-nss' wrt_core/compilecfg/jdcloud_ipq60xx_ppenss.ini || fail "ppenss ini 分支不对"
grep -Fxq 'CONFIG_ATH11K_NSS_WIFI=y' "$PP" || fail "ppenss 缺 ATH11K_NSS_WIFI"
grep -Fxq 'CONFIG_PACKAGE_kmod-nss-wifi-drv=y' "$PP" || fail "ppenss 缺 kmod-nss-wifi-drv"
! grep -Eq '^CONFIG_PACKAGE_ath11k-firmware-[a-z0-9]+-ddwrt=' "$PP" || fail "ppenss 不应含 main 树不存在的 -ddwrt 固件符号"
grep -Fq 'jdcloud_ipq60xx_ppenss' wrt_core/modules/feeds.sh || fail "feeds.sh 未按 ppenss 条件加 nss feed"
grep -Fq 'nss-packages.git;ppe-nss' wrt_core/modules/feeds.sh || fail "nss feed 地址不对"
grep -Fq 'jdcloud_ipq60xx_ppenss' build.sh || fail "build.sh 未对 ppenss 跳过 nss.config 片段"
# ppenss 首编 run 52741592993 失败修复: haproxy 不删 packages 版、
# oaf 补 linux/string.h。vlmcsd 当时去掉, 后查明是 main 树 git 源打包
# 格式换 .tar.zst 后 PKG_MIRROR_HASH 对不上, fix_vlmcsd_mirror_hash
# 修正后恢复选中 (2026-12-31 用户要求补回 KMS/autocore/FullCone)
grep -Fxq 'CONFIG_PACKAGE_luci-app-vlmcsd=y' "$PP" || fail "ppenss 缺 luci-app-vlmcsd"
# run 52984204585: lean/autocore 按架构分 variant, 包名 autocore-arm,
# 写 plain autocore 会被 defconfig 丢弃
grep -Fxq 'CONFIG_PACKAGE_autocore-arm=y' "$PP" || fail "ppenss 缺 autocore-arm"
! grep -Fxq 'CONFIG_PACKAGE_autocore=y' "$PP" || fail "ppenss 不应写 plain autocore (会被 defconfig 丢弃)"
# sonic FullCone (TCP+UDP): 选 fullconenat-sonic, 旧 UDP-only 外置
# 模块 kmod-nft-fullcone 同名表达式互斥必须关
grep -Fxq 'CONFIG_PACKAGE_fullconenat-sonic=y' "$PP" || fail "ppenss 缺 fullconenat-sonic"
grep -Fxq '# CONFIG_PACKAGE_kmod-nft-fullcone is not set' "$PP" || fail "ppenss 未关 kmod-nft-fullcone (与 sonic 互斥)"
grep -Fq 'fix_vlmcsd_mirror_hash' wrt_core/modules/packages.sh || fail "packages.sh 缺 fix_vlmcsd_mirror_hash"
grep -Fq 'e7417aa33ebd6a2a9f2c0e5831b1db02d1b9141ef40f3f660c66f3228184d4b3' wrt_core/modules/packages.sh || fail "fix_vlmcsd_mirror_hash 的 .tar.zst hash 不对"
grep -Fq 'fix_vlmcsd_mirror_hash' wrt_core/update.sh || fail "update.sh 未调用 fix_vlmcsd_mirror_hash"
grep -Fq 'add_fullcone_support' wrt_core/modules/packages.sh || fail "packages.sh 缺 add_fullcone_support"
grep -Fq 'add_fullcone_support' wrt_core/update.sh || fail "update.sh 未调用 add_fullcone_support"
for p in 001-libnftnl-add-fullcone-expression-support.patch \
         002-nftables-add-fullcone-expression-support.patch; do
    [ -s "wrt_core/patches/fullcone/$p" ] || fail "缺 fullcone 补丁 $p"
    grep -Fq "$p" wrt_core/modules/packages.sh || fail "add_fullcone_support 未安装补丁 $p"
done
for p in kernel/984-add-sonic-fullcone-support.patch \
         kernel/985-add-sonic-fullcone-to-ipt.patch \
         kernel/986-add-sonic-fullcone-to-nft.patch \
         firewall4/001-sonic-fullcone.patch \
         firewall4/002-default-enable-fullcone.patch \
         firewall4/003-fullcone-src-subnets-counter.patch \
         package/fullconenat-sonic/Makefile \
         package/fullconenat-sonic/files/90-fullconenat-sonic \
         package/fullconenat-sonic/files/fullcone-stats; do
    [ -s "wrt_core/patches/fullcone-sonic/$p" ] || fail "缺 sonic fullcone 文件 $p"
    grep -Fq "$(basename "$p")" wrt_core/modules/packages.sh || fail "add_fullcone_support 未安装 $p"
done
grep -Fq 'hack-7.3' wrt_core/modules/packages.sh || fail "sonic 内核补丁未装入 hack-7.3"
grep -Fq '# CONFIG_NF_NAT_FULLCONE is not set' wrt_core/modules/packages.sh || fail "generic config-7.3 未登记 NF_NAT_FULLCONE (hack 205 会 abort)"
! grep -Eq '^  DEPENDS:=.*LINUX_6_18' wrt_core/patches/fullcone-sonic/package/fullconenat-sonic/Makefile || fail "fullconenat-sonic 仍有 LINUX_6_18 门控 (7.3 会被 defconfig 丢弃)"
! grep -Eq '^KCONFIG:=.*UDPLITE' wrt_core/patches/fullcone-sonic/package/fullconenat-sonic/Makefile || fail "fullconenat-sonic 仍选 7.x 已移除的 UDPLITE"
grep -Fq 'CONFIG_NF_NAT_FULLCONE=y' wrt_core/patches/fullcone-sonic/package/fullconenat-sonic/Makefile || fail "fullconenat-sonic KCONFIG 未开 NF_NAT_FULLCONE"
! grep -Fq 'udplite' wrt_core/patches/fullcone-sonic/firewall4/001-sonic-fullcone.patch || fail "fw4 sonic 模板仍含 udplite (7.3 nft 不认, 规则加载失败)"
grep -Fq 'ct status dnat' wrt_core/patches/fullcone-sonic/firewall4/001-sonic-fullcone.patch || fail "fw4 sonic 补丁缺 ct status dnat 放行"
grep -Fq '/usr/share/fullconenat-sonic/version' wrt_core/patches/luci-ppenss.patch || fail "luci fullcone 特性探测未指向 sonic 标记文件"
! grep -Fq 'fullcone6' wrt_core/patches/luci-ppenss.patch || fail "luci 仍有 sonic 不认的 fullcone6 开关"
grep -Fq 'patch_luci_ppenss' wrt_core/modules/packages.sh || fail "packages.sh 缺 patch_luci_ppenss"
grep -Fq 'patch_luci_ppenss' wrt_core/update.sh || fail "update.sh 未调用 patch_luci_ppenss"
[ -s wrt_core/patches/luci-ppenss.patch ] || fail "缺 luci-ppenss.patch"
grep -Fq 'getCPUInfo' wrt_core/patches/luci-ppenss.patch || fail "luci-ppenss.patch 缺 getCPUInfo (状态页 CPU 显示)"
# fullcone_src 段限制 + 命中计数器
grep -Fq 'fullcone_src' wrt_core/patches/fullcone-sonic/firewall4/003-fullcone-src-subnets-counter.patch || fail "003 补丁缺 fullcone_src 段限制"
grep -Fq "list   fullcone_src" wrt_core/patches/fullcone-sonic/firewall4/003-fullcone-src-subnets-counter.patch || fail "003 补丁默认配置缺 fullcone_src 段"
grep -Fq '10.10.10.0/24' wrt_core/patches/fullcone-sonic/firewall4/003-fullcone-src-subnets-counter.patch || fail "003 补丁默认段不是 10.10.10.0/24"
grep -Fq 'counter fullcone' wrt_core/patches/fullcone-sonic/firewall4/003-fullcone-src-subnets-counter.patch || fail "003 补丁 fullcone 规则缺 nft counter"
grep -Fq 'fullcone_src=10.10.10.0/24' wrt_core/patches/fullcone-sonic/package/fullconenat-sonic/files/90-fullconenat-sonic || fail "uci-defaults 未给新启用 wan 设默认 fullcone_src"
grep -Fq 'fullcone-stats' wrt_core/patches/fullcone-sonic/package/fullconenat-sonic/Makefile || fail "fullconenat-sonic 包未安装 fullcone-stats"
grep -Fq 'fullcone_src' wrt_core/patches/luci-ppenss.patch || fail "luci 缺 fullcone_src 段列表"
grep -Fq 'getFullconeStats' wrt_core/patches/luci-ppenss.patch || fail "luci 缺 getFullconeStats 计数显示"
grep -Fq 'Enable FullCone NAT' wrt_core/patches/luci-ppenss.patch || fail "luci-ppenss.patch 缺 FullCone 开关"
grep -Fq 'feeds install -p small8 -f autocore' wrt_core/modules/packages.sh || fail "install_small8 未对 ppenss 装 autocore"
grep -Fq 'feeds/small8/lean/autocore/files/arm/sbin' wrt_core/modules/system.sh || fail "fix_default_set 未处理 ppenss feed autocore 真实路径 lean/autocore/files/arm/sbin (cpuinfo 同名冲突)"
grep -Fq '"$pkg" == "haproxy"' wrt_core/modules/packages.sh || fail "packages.sh 未对 ppenss 保留 haproxy"
grep -Fq 'fix_oaf_string_h' wrt_core/modules/packages.sh || fail "packages.sh 缺 fix_oaf_string_h"
grep -Fq 'linux/string.h' wrt_core/modules/packages.sh || fail "fix_oaf_string_h 未补 linux/string.h"
grep -Fq 'fix_oaf_string_h' wrt_core/update.sh || fail "update.sh 未调用 fix_oaf_string_h"
# run 52760613157: 只补 fwx.h 不够 (fwx_main.c 不经 fwx.h), 必须覆盖全部 .c
grep -Fq 'oaf/src"/*.c' wrt_core/modules/packages.sh || grep -Fq '*.c' wrt_core/modules/packages.sh || fail "fix_oaf_string_h 未覆盖 oaf 全部 .c"
# run 52867993287: Linux 7.2+ 移除 strncpy, oaf 30 处按语义替换
grep -Fq 'fix_oaf_strncpy' wrt_core/modules/packages.sh || fail "packages.sh 缺 fix_oaf_strncpy"
grep -Fq 'fix_oaf_strncpy' wrt_core/update.sh || fail "update.sh 未调用 fix_oaf_strncpy"
grep -Fq 'strscpy(node->app_name' wrt_core/modules/packages.sh || fail "fix_oaf_strncpy 缺 strscpy 替换"
grep -Fq 'memmove(s, start, len)' wrt_core/modules/packages.sh || fail "fix_oaf_strncpy 缺 memmove 替换"
grep -Fq 'min_t(size_t, p - begin' wrt_core/modules/packages.sh || fail "fix_oaf_strncpy 片段拷贝未限界"
# run 52891871652: 多语句替换在无大括号 if/else 下致 else 悬空, 必须逗号表达式/大括号
grep -Fq "(memcpy(\$dst, begin, min_t(size_t, p - begin, sizeof(\$dst) - 1)), \$dst[sizeof(\$dst) - 1]" wrt_core/modules/packages.sh || fail "fix_oaf_strncpy 片段替换非逗号表达式单语句"
grep -Fq "(memcpy(feature_buf, pos, min_t(size_t, len, MAX_FEATURE_LINE_LEN - 1)), feature_buf[MAX_FEATURE_LINE_LEN - 1]" wrt_core/modules/packages.sh || fail "fix_oaf_strncpy feature_buf 替换非逗号表达式单语句"
grep -Fq 'strncpy(pos, begin, p - begin);|\t\t\t{' wrt_core/modules/packages.sh || fail "fix_oaf_strncpy pos if/else 处未加大括号"
# run 52914859544: fwx_client.c 用 NF_IP_PRI_FIRST/LAST 缺 netfilter_ipv4.h
# (7.3.11 枚举仍在该头文件, 非常量移除; 补 include, 不许宏定义兼容)
grep -Fq 'fix_oaf_netfilter_h' wrt_core/modules/packages.sh || fail "packages.sh 缺 fix_oaf_netfilter_h"
grep -Fq 'fix_oaf_netfilter_h' wrt_core/update.sh || fail "update.sh 未调用 fix_oaf_netfilter_h"
grep -Fq 'linux/netfilter_ipv4.h' wrt_core/modules/packages.sh || fail "fix_oaf_netfilter_h 未补 linux/netfilter_ipv4.h"
grep -Fq "grep -q 'NF_IP_PRI_'" wrt_core/modules/packages.sh || fail "fix_oaf_netfilter_h 未按 NF_IP_PRI_ 用量覆盖全部 .c"
! grep -Fq '#define NF_IP_PRI_FIRST' wrt_core/modules/packages.sh || fail "NF_IP_PRI_FIRST 是枚举常量, 不许宏定义兼容 (会重定义冲突)"
grep -Fq 'make download 失败, 重试一次' build.sh || fail "build.sh make download 无重试 (源站瞬时失败)"
# run 52984204585 四处失败防回退:
# 1. libnftnl 补丁只改 Makefile.am 触发 automake-1.17 重新生成 (runner 无),
#    必须同步改 Makefile.in 且其段在补丁末尾 (mtime 不旧于 Makefile.am)
grep -Fq 'b/src/Makefile.in' wrt_core/patches/fullcone/001-libnftnl-add-fullcone-expression-support.patch || fail "libnftnl fullcone 补丁未同步改 Makefile.in (会触发 automake 重新生成)"
grep -Fq 'expr/fullcone.lo' wrt_core/patches/fullcone/001-libnftnl-add-fullcone-expression-support.patch || fail "libnftnl Makefile.in 补丁缺 fullcone.lo"
[ "$(grep -n '^--- a/src/' wrt_core/patches/fullcone/001-libnftnl-add-fullcone-expression-support.patch | tail -1 | cut -d: -f2)" = "--- a/src/Makefile.in" ] || fail "libnftnl Makefile.in 补丁段不在末尾 (mtime 顺序保证失效)"
# 3. sonic 替换后旧 kmod-nft-fullcone 的 hash 修复已删, 不许回潮
! grep -Fq 'fix_fullconenat_nft_mirror_hash' wrt_core/modules/packages.sh || fail "旧 fix_fullconenat_nft_mirror_hash 未删"
! grep -Fq 'fix_fullconenat_nft_mirror_hash' wrt_core/update.sh || fail "update.sh 仍调用旧 fix_fullconenat_nft_mirror_hash"
# 4. lean vlmcsd 必须传 NOCACHE CC (ccache 前缀撑破 -DVLMCSD_COMPILER)
grep -Fq 'other/lean/vlmcsd/Makefile' wrt_core/modules/packages.sh || fail "fix_vlmcsd 未处理实际安装的 lean vlmcsd"
grep -Fq 'MAKE_FLAGS += CC="$(TARGET_CC_NOCACHE)"' wrt_core/modules/packages.sh || fail "lean vlmcsd 未补 TARGET_CC_NOCACHE"
# run 53054462852: lean 版 MAKE_FLAGS 是续行 (下一行 tab -C ...),
# sed 替换丢行尾反斜杠致 recipe commences before first target,
# vlmcsd 包不存在, package/install 才失败。替换必须保留续行。
grep -Fq 'MAKE_FLAGS += CC="$(TARGET_CC_NOCACHE)" \\|' wrt_core/modules/packages.sh || fail "lean vlmcsd sed 替换未保留 MAKE_FLAGS 续行反斜杠 (run 53054462852)"

echo "=== smartdns 替换版 Makefile 的 rust include 必须改指主树 include/ ==="
# ImmortalWrt packages feed 无 lang/rust, 原路径不存在会让选中 smartdns 的
# 型号 (sbe1v1k/x64/dell) 编译失败; jdcloud 关掉 smartdns 不受影响
grep -Fq 's|include $(TOPDIR)/feeds/packages/lang/rust/rust-package.mk|include $(INCLUDE_DIR)/rust-package.mk|' wrt_core/modules/packages.sh \
    || fail "update_smartdns 未修正 rust-package.mk include 路径"

echo "=== sbe1v1k: 单设备符号形式 + nss 片段不误追加 ==="
SBE=wrt_core/deconfig/sbe1v1k_immwrt.config
grep -Fxq 'CONFIG_TARGET_qualcommbe_ipq95xx_DEVICE_askey_sbe1v1k=y' "$SBE" \
    || fail "sbe1v1k 设备符号不是单设备形式"
! grep -Eq '^CONFIG_TARGET_DEVICE_qualcommbe' "$SBE" \
    || fail "sbe1v1k 不应使用多 profile 设备符号形式 (defconfig 会丢弃)"
grep -Fq 'grep -qE "^CONFIG_TARGET_qualcommax_(ipq60xx|ipq807x)=y"' build.sh \
    || fail "build.sh nss 片段条件未锚定 CONFIG 行 (注释字样会误触发)"
! grep -Eq '^CONFIG_PACKAGE_luci-app-ssr-plus_INCLUDE_Socks' wrt_core/deconfig/proxy.config \
    || fail "proxy.config 仍含上游已移除的 ssr-plus Socks 符号"

echo "PASS: test_config_profiles"
