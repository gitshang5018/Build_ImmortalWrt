#!/usr/bin/env bash

fix_default_set() {
    local autocore_base_dir
    local autocore_files_dir
    local patched_autocore=0

    normalize_luci_theme_dependencies

    if ! is_build_device "gehua_ghl-r-001_immwrt"; then
        install -Dm544 "$BASE_PATH/patches/990_set_argon_primary" "$BUILD_DIR/package/base-files/files/etc/uci-defaults/990_set_argon_primary"
    fi
    install -Dm544 "$BASE_PATH/patches/991_custom_settings" "$BUILD_DIR/package/base-files/files/etc/uci-defaults/991_custom_settings"
    install -Dm544 "$BASE_PATH/patches/992_set-wifi-uci.sh" "$BUILD_DIR/package/base-files/files/etc/uci-defaults/992_set-wifi-uci.sh"
    # radio 晚于 uci-defaults 出现时 (NSS 机型 ath11k 在 START=19 才加载), 由 ieee80211 hotplug 补跑 992
    install -Dm755 "$BASE_PATH/patches/99-custom-wifi-hotplug" "$BUILD_DIR/package/base-files/files/etc/hotplug.d/ieee80211/99-custom-wifi"
    if is_build_device "x64_immwrt" || is_build_device "dell_wyse_3040_immwrt"; then
        install -Dm544 "$BASE_PATH/patches/993_x64_performance_defaults" "$BUILD_DIR/package/base-files/files/etc/uci-defaults/993_x64_performance_defaults"
    fi

    for autocore_base_dir in \
        "$BUILD_DIR/package/viking/autocore" \
        "$BUILD_DIR/package/emortal/autocore" \
        "$BUILD_DIR/package/lean/autocore"; do
        [ -d "$autocore_base_dir" ] || continue

        for autocore_files_dir in \
            "$autocore_base_dir/files" \
            "$autocore_base_dir/files/sbin" \
            "$autocore_base_dir/files/generic" \
            "$autocore_base_dir/files/x86"; do
            if [ -d "$autocore_files_dir" ]; then
                install -Dm755 "$BASE_PATH/patches/tempinfo" "$autocore_files_dir/tempinfo"
                install -Dm755 "$BASE_PATH/patches/cpuinfo" "$autocore_files_dir/cpuinfo"
                patched_autocore=1
            fi
        done
    done

    # ppenss 的 autocore 来自 small8 feed (lean/autocore, autocore-arm 包
    # 从 files/arm/sbin 装 cpuinfo/tempinfo): 把增强版写进 feed 包里,
    # 避免与 base-files 的 /sbin 副本同名冲突 (两包同文件)
    if [ "$patched_autocore" = "0" ] && is_build_device "jdcloud_ipq60xx_ppenss" && \
       [ -d "$BUILD_DIR/feeds/small8/lean/autocore/files/arm/sbin" ]; then
        install -Dm755 "$BASE_PATH/patches/tempinfo" "$BUILD_DIR/feeds/small8/lean/autocore/files/arm/sbin/tempinfo"
        install -Dm755 "$BASE_PATH/patches/cpuinfo" "$BUILD_DIR/feeds/small8/lean/autocore/files/arm/sbin/cpuinfo"
        patched_autocore=1
    fi

    if [ "$patched_autocore" = "0" ]; then
        install -Dm755 "$BASE_PATH/patches/tempinfo" "$BUILD_DIR/package/base-files/files/sbin/tempinfo"
        install -Dm755 "$BASE_PATH/patches/cpuinfo" "$BUILD_DIR/package/base-files/files/sbin/cpuinfo"
    fi
}

normalize_luci_theme_dependencies() {
    local theme_package_name="${THEME_SET,,}"
    local search_paths=()

    theme_package_name="${theme_package_name:-argon}"

    if [ -d "$BUILD_DIR/feeds/luci" ]; then
        search_paths+=("$BUILD_DIR/feeds/luci")
    fi
    if [ -d "$BUILD_DIR/package/feeds/luci" ]; then
        search_paths+=("$BUILD_DIR/package/feeds/luci")
    fi

    if [ ${#search_paths[@]} -gt 0 ]; then
        find "${search_paths[@]}" -type f -name "Makefile" -exec sed -i \
            -e "s/luci-theme-bootstrap/luci-theme-$theme_package_name/g" \
            -e 's/luci-theme-Argon/luci-theme-argon/g' \
            -e 's/luci-theme-Design/luci-theme-design/g' \
            {} \;
    fi
}

fix_miniupnpd() {
    local miniupnpd_dir="$BUILD_DIR/feeds/packages/net/miniupnpd"
    local patch_file="999-chanage-default-leaseduration.patch"

    if [ -d "$miniupnpd_dir" ] && [ -f "$BASE_PATH/patches/$patch_file" ]; then
        install -Dm644 "$BASE_PATH/patches/$patch_file" "$miniupnpd_dir/patches/$patch_file"
    fi
}

change_dnsmasq2full() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        return
    fi

    if ! grep -q "dnsmasq-full" $BUILD_DIR/include/target.mk; then
        sed -i 's/dnsmasq/dnsmasq-full/g' ./include/target.mk
    fi
}

fix_mk_def_depends() {
    sed -i 's/libustream-mbedtls/libustream-openssl/g' $BUILD_DIR/include/target.mk 2>/dev/null
    if [ -f $BUILD_DIR/target/linux/qualcommax/Makefile ]; then
        sed -i 's/wpad-openssl/wpad-mesh-openssl/g' $BUILD_DIR/target/linux/qualcommax/Makefile
    fi
}

fix_kconfig_recursive_dependency() {
    local file="$BUILD_DIR/scripts/package-metadata.pl"
    if [ -f "$file" ]; then
        sed -i 's/<PACKAGE_\$pkgname/!=y/g' "$file"
        echo "已修复 package-metadata.pl 的 Kconfig 递归依赖生成逻辑。"
    fi
}

update_default_lan_addr() {
    local CFG_PATH="$BUILD_DIR/package/base-files/files/bin/config_generate"
    if [ -f $CFG_PATH ]; then
        sed -i 's/192\.168\.[0-9]*\.[0-9]*/'$LAN_ADDR'/g' $CFG_PATH
    fi
}

remove_something_nss_kmod() {
    local ipq_mk_path="$BUILD_DIR/target/linux/qualcommax/Makefile"
    local target_mks=("$BUILD_DIR/target/linux/qualcommax/ipq60xx/target.mk" "$BUILD_DIR/target/linux/qualcommax/ipq807x/target.mk")

    # 旧 qca-nss-drv 架构才有这些包; 新架构 (nss-wifi-drv + qca_edma/qca_ppe) 下全部不存在,
    # 检测不到时跳过并提示, 避免误以为"已裁剪"。
    local found_legacy_nss=0
    for target_mk in "${target_mks[@]}"; do
        if [ -f "$target_mk" ] && grep -q 'kmod-qca-nss-crypto' "$target_mk"; then
            found_legacy_nss=1
            sed -i 's/kmod-qca-nss-crypto//g' "$target_mk"
        fi
    done
    if [ -f "$ipq_mk_path" ] && grep -q 'kmod-qca-nss-' "$ipq_mk_path"; then
        found_legacy_nss=1
    fi
    if [ "$found_legacy_nss" = "0" ]; then
        echo "提示: 上游未使用旧 qca-nss-drv 包 (kmod-qca-nss-*), 跳过 NSS kmod 裁剪"
    fi

    if [ -f "$ipq_mk_path" ]; then
        sed -i '/kmod-qca-nss-drv-eogremgr/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-gre/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-map-t/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-match/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-mirror/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-tun6rd/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-tunipip6/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-drv-vxlanmgr/d' "$ipq_mk_path"
        sed -i '/kmod-qca-nss-macsec/d' "$ipq_mk_path"

        sed -i 's/automount //g' "$ipq_mk_path"
        sed -i 's/cpufreq //g' "$ipq_mk_path"
    fi
}

update_affinity_script() {
    local affinity_script_dir="$BUILD_DIR/target/linux/qualcommax"

    if [ -d "$affinity_script_dir" ]; then
        # 仅替换上游的 IRQ 绑核脚本, 保留上游 set-irq-affinity (START=99)。
        # 后者不 pin 任何 IRQ, 只负责有线队列的 RPS/XPS 与全局 rps_sock_flow_entries,
        # 与 qca-nss-pbuf.init 写入的 dev.nss.rps.hash_bitmap 配套;
        # 早前把它一并删除, 等于静默关掉了上游的软件分发通路。
        find "$affinity_script_dir" -name "smp_affinity" -exec rm -f {} \;
        install -Dm755 "$BASE_PATH/patches/smp_affinity" "$affinity_script_dir/base-files/etc/init.d/smp_affinity"
    fi
}

fix_hash_value() {
    local makefile_path="$1"
    local old_hash="$2"
    local new_hash="$3"
    local package_name="$4"

    if [ -f "$makefile_path" ]; then
        sed -i "s/$old_hash/$new_hash/g" "$makefile_path"
        echo "已修正 $package_name 的哈希值。"
    fi
}

apply_hash_fixes() {
    # 已在 update_smartdns 中全局跳过 hash 检查，此处无需再处理旧版本 hash
    :
}

fix_mkpkg_format_invalid() {
    if [[ $BUILD_DIR =~ "imm-nss" ]]; then
        if [ -f $BUILD_DIR/feeds/small8/v2ray-geodata/Makefile ]; then
            sed -i 's/VER)-\$(PKG_RELEASE)/VER)-r\$(PKG_RELEASE)/g' $BUILD_DIR/feeds/small8/v2ray-geodata/Makefile
        fi
        if [ -f $BUILD_DIR/feeds/small8/luci-lib-taskd/Makefile ]; then
            sed -i 's/>=1\.0\.3-1/>=1\.0\.3-r1/g' $BUILD_DIR/feeds/small8/luci-lib-taskd/Makefile
        fi
        if [ -f $BUILD_DIR/feeds/small8/luci-app-quickstart/Makefile ]; then
            sed -i 's/PKG_VERSION:=0\.8\.16-1/PKG_VERSION:=0\.8\.16/g' $BUILD_DIR/feeds/small8/luci-app-quickstart/Makefile
            sed -i 's/PKG_RELEASE:=$/PKG_RELEASE:=1/g' $BUILD_DIR/feeds/small8/luci-app-quickstart/Makefile
        fi
        if [ -f $BUILD_DIR/feeds/small8/luci-app-store/Makefile ]; then
            sed -i 's/PKG_VERSION:=0\.1\.27-1/PKG_VERSION:=0\.1\.27/g' $BUILD_DIR/feeds/small8/luci-app-store/Makefile
            sed -i 's/PKG_RELEASE:=$/PKG_RELEASE:=1/g' $BUILD_DIR/feeds/small8/luci-app-store/Makefile
        fi
    fi
}

change_cpuusage() {
    local luci_rpc_path="$BUILD_DIR/feeds/luci/modules/luci-base/root/usr/share/rpcd/ucode/luci"
    local qualcommax_sbin_dir="$BUILD_DIR/target/linux/qualcommax/base-files/sbin"
    local filogic_sbin_dir="$BUILD_DIR/target/linux/mediatek/filogic/base-files/sbin"

    if [ -f "$luci_rpc_path" ]; then
        sed -i "s#const fd = popen('top -n1 | awk \\\'/^CPU/ {printf(\"%d%\", 100 - \$8)}\\\'')#const cpuUsageCommand = access('/sbin/cpuusage') ? '/sbin/cpuusage' : 'top -n1 | awk \\\'/^CPU/ {printf(\"%d%\", 100 - \$8)}\\\''#g" "$luci_rpc_path"
        sed -i '/cpuUsageCommand/a \\t\t\tconst fd = popen(cpuUsageCommand);' "$luci_rpc_path"
    fi

    local old_script_path="$BUILD_DIR/package/base-files/files/sbin/cpuusage"
    if [ -f "$old_script_path" ]; then
        rm -f "$old_script_path"
    fi

    # 上游已自带 /sbin/cpuusage 时不覆盖: VIKINGYFY 版会显示 PPE active_flows 与 NSS flow_stats,
    # 而仓库版读取的 qca-nss-drv / ecm debugfs 在新架构下不存在, 覆盖后状态页只剩 CPU 占用。
    if [ -d "$BUILD_DIR/target/linux/qualcommax" ]; then
        if [ -f "$qualcommax_sbin_dir/cpuusage" ]; then
            echo "提示: 上游已提供 qualcommax /sbin/cpuusage, 保留上游版本"
        else
            install -Dm755 "$BASE_PATH/patches/cpuusage" "$qualcommax_sbin_dir/cpuusage"
        fi
    fi
    if [ -d "$BUILD_DIR/target/linux/mediatek" ]; then
        if [ -f "$filogic_sbin_dir/cpuusage" ]; then
            echo "提示: 上游已提供 filogic /sbin/cpuusage, 保留上游版本"
        else
            install -Dm755 "$BASE_PATH/patches/hnatusage" "$filogic_sbin_dir/cpuusage"
        fi
    fi
}

update_tcping() {
    local tcping_path="$BUILD_DIR/feeds/small8/tcping/Makefile"
    local url="https://raw.githubusercontent.com/Openwrt-Passwall/openwrt-passwall-packages/refs/heads/main/tcping/Makefile"

    if [ -d "$(dirname "$tcping_path")" ]; then
        echo "正在更新 tcping Makefile..."
        if ! curl -fsSL -o "$tcping_path" "$url"; then
            echo "错误：从 $url 下载 tcping Makefile 失败" >&2
            exit 1
        fi
    fi
}

set_custom_task() {
    local sh_dir="$BUILD_DIR/package/base-files/files/etc/init.d"
    cat <<'EOF' >"$sh_dir/custom_task"
#!/bin/sh /etc/rc.common
START=99

# CPU 调速器设为 performance, 每次开机执行:
# 991_custom_settings 属 uci-defaults, 只在首启跑一次; 内核默认 schedutil,
# cpufreq 包已从 DEFAULT_PACKAGES 移除, 旧的 qca-nss-pbuf 在新 NSS 架构下也不存在,
# 没有其它地方会在之后的开机中设置。无 cpufreq 时 glob 不匹配, 安全跳过。
set_cpu_governor() {
    local cpufreq_dir="${CPUFREQ_DIR:-/sys/devices/system/cpu/cpufreq}" policy
    for policy in "$cpufreq_dir"/policy*; do
        [ -f "$policy/scaling_governor" ] || continue
        echo performance > "$policy/scaling_governor" 2>/dev/null
        [ -f "$policy/scaling_min_freq" ] && cat "$policy/cpuinfo_max_freq" > "$policy/scaling_min_freq" 2>/dev/null
    done
    return 0
}

boot() {
    set_cpu_governor

    # 移除旧版每日 drop_caches 定时任务: 清空页缓存/dentry 只会导致缓存重新预热, 对性能无益
    sed -i '/drop_caches/d' /etc/crontabs/root


    sed -i '/wireguard_watchdog/d' /etc/crontabs/root

    local wg_ifname=$(wg show | awk '/interface/ {print $2}')

    if [ -n "$wg_ifname" ]; then
        echo "*/15 * * * * /usr/bin/wireguard_watchdog" >>/etc/crontabs/root
        uci set system.@system[0].cronloglevel='9'
        uci commit system
        /etc/init.d/cron restart
    fi

    crontab /etc/crontabs/root

    # 开机后关闭 ath11k 内部统计, 降低 Wi-Fi 高并发下的 CPU 软中断与抖动
    if [ -d /sys/kernel/debug/ath11k ]; then
        find /sys/kernel/debug/ath11k -name stats_disable 2>/dev/null | while read -r sf; do
            echo 1 > "$sf" 2>/dev/null
        done
    fi

    # 收紧 ECM 延迟硬件卸载包数至 1
    if [ -d /sys/kernel/debug/ecm/ecm_classifier_default ]; then
        echo 1 > /sys/kernel/debug/ecm/ecm_classifier_default/accel_delay_pkts 2>/dev/null
    fi

    # 核心网络守护进程 OOM 保护: dnsmasq/hostapd 被 procd 重启后是新 PID, 开机设一次会失效,
    # 故装 cron 每分钟重设; 用 -900 而非 -1000, 守护进程自身泄漏时内核仍可回收。
    sed -i '/oom_guard/d' /etc/crontabs/root
    echo "* * * * * /usr/sbin/oom_guard" >>/etc/crontabs/root
    crontab /etc/crontabs/root
    /usr/sbin/oom_guard

    # 上次崩溃的内核日志 (ramoops/pstore) 落盘到 /etc/crashlog, 保留最近 5 份
    if [ -d /sys/fs/pstore ] && [ -n "$(ls /sys/fs/pstore 2>/dev/null)" ]; then
        local crash_dir="/etc/crashlog/$(date +%Y%m%d-%H%M%S)"
        mkdir -p "$crash_dir" && cp /sys/fs/pstore/* "$crash_dir"/ 2>/dev/null && rm -f /sys/fs/pstore/*
        ls -1d /etc/crashlog/*/ 2>/dev/null | sort -r | awk 'NR>5' | xargs -r rm -rf
        logger -t custom_task "检测到上次崩溃日志, 已保存到 $crash_dir"
    fi
}
EOF
    chmod +x "$sh_dir/custom_task"

    local sbin_dir="$BUILD_DIR/package/base-files/files/usr/sbin"
    mkdir -p "$sbin_dir"
    cat <<'EOF' >"$sbin_dir/oom_guard"
#!/bin/sh
# 给核心网络守护进程设 OOM 保护 (custom_task 开机及 cron 每分钟调用)
for p in hostapd wpa_supplicant dnsmasq netifd ubusd; do
    for pid in $(pidof "$p" 2>/dev/null); do
        [ "$(cat /proc/$pid/oom_score_adj 2>/dev/null)" = "-900" ] || echo -900 > "/proc/$pid/oom_score_adj" 2>/dev/null
    done
done
exit 0
EOF
    chmod +x "$sbin_dir/oom_guard"
}

apply_passwall_tweaks() {
    local chnlist_path="$BUILD_DIR/feeds/passwall/luci-app-passwall/root/usr/share/passwall/rules/chnlist"
    if [ -f "$chnlist_path" ]; then
        >"$chnlist_path"
    fi

    local xray_util_path="$BUILD_DIR/feeds/passwall/luci-app-passwall/luasrc/passwall/util_xray.lua"
    if [ -f "$xray_util_path" ]; then
        sed -i 's/maxRTT = "1s"/maxRTT = "2s"/g' "$xray_util_path"
        sed -i 's/sampling = 3/sampling = 5/g' "$xray_util_path"
    fi
}

# 判断本次构建是否使用 APK 包管理 (CONFIG_USE_APK)。
# 该函数在 update.sh 阶段运行, 此时 .config 尚未生成, 因此按 build.sh apply_config 的追加顺序
# (设备配置 -> compile_base.config, 歌华链不追加 compile_base) 读取片段, 后出现者生效;
# 均未设置时取上游 Config-build.in 的默认值 (default y)。上游没有 USE_APK 选项则只能是 opkg。
# 注意: 上游虽已删除 include/package-ipkg.mk (并入 package-pack.mk), 但 USE_APK=n 时仍用 opkg 构建,
# 所以不能用 package-ipkg.mk 是否存在来判断。
build_uses_apk() {
    local build_in="$BUILD_DIR/config/Config-build.in"
    local result frag line
    local frags=()

    if [ ! -f "$build_in" ] || ! grep -q '^[[:space:]]*config USE_APK' "$build_in"; then
        return 1
    fi
    result=y
    if [ -n "${BUILD_DEVICE:-}" ]; then
        frags+=("$BASE_PATH/deconfig/$BUILD_DEVICE.config")
        if [ "$BUILD_DEVICE" != "gehua_ghl-r-001_immwrt" ]; then
            frags+=("$BASE_PATH/deconfig/compile_base.config")
        fi
    fi
    for frag in "${frags[@]}"; do
        [ -f "$frag" ] || continue
        line=$(grep -E '^(CONFIG_USE_APK=|# CONFIG_USE_APK is not set)' "$frag" | tail -n 1)
        case "$line" in
        "CONFIG_USE_APK=y") result=y ;;
        "CONFIG_USE_APK=n" | "# CONFIG_USE_APK is not set") result=n ;;
        esac
    done
    [ "$result" = "y" ]
}

install_opkg_distfeeds() {
    local emortal_def_dir="$BUILD_DIR/package/emortal/default-settings"
    local distfeeds_conf="$emortal_def_dir/files/99-distfeeds.conf"

    # APK 固件没有 /etc/opkg, 写死的 24.10-SNAPSHOT opkg 源既用不上也会在首启 mv 失败
    if build_uses_apk; then
        echo "提示: 本次构建使用 APK (CONFIG_USE_APK=y), 跳过 opkg distfeeds 安装"
        return 0
    fi

    if [ -d "$emortal_def_dir" ] && [ ! -f "$distfeeds_conf" ]; then
        cat <<'EOF' >"$distfeeds_conf"
src/gz openwrt_base https://downloads.immortalwrt.org/releases/24.10-SNAPSHOT/packages/aarch64_cortex-a53/base/
src/gz openwrt_luci https://downloads.immortalwrt.org/releases/24.10-SNAPSHOT/packages/aarch64_cortex-a53/luci/
src/gz openwrt_packages https://downloads.immortalwrt.org/releases/24.10-SNAPSHOT/packages/aarch64_cortex-a53/packages/
src/gz openwrt_routing https://downloads.immortalwrt.org/releases/24.10-SNAPSHOT/packages/aarch64_cortex-a53/routing/
src/gz openwrt_telephony https://downloads.immortalwrt.org/releases/24.10-SNAPSHOT/packages/aarch64_cortex-a53/telephony/
EOF

        sed -i "/define Package\/default-settings\/install/a\\
\\t\$(INSTALL_DIR) \$(1)/etc\\n\
\t\$(INSTALL_DATA) ./files/99-distfeeds.conf \$(1)/etc/99-distfeeds.conf\n" $emortal_def_dir/Makefile

        sed -i "/exit 0/i\\
[ -f \'/etc/99-distfeeds.conf\' ] && mv \'/etc/99-distfeeds.conf\' \'/etc/opkg/distfeeds.conf\'\n\
sed -ri \'/check_signature/s@^[^#]@#&@\' /etc/opkg.conf\n" $emortal_def_dir/files/99-default-settings
    fi
}

update_nss_pbuf_performance() {
    # 上游已废弃 pbuf.uci 转由 qca-nss-pbuf.init 直接硬编码 governor="schedutil",
    # 在开机后会覆盖 991_custom_settings 的 performance 设置并引入调频延迟.
    # 此处在构建期统一修正为 performance, 确保整机调频与 NSS 高吞吐策略始终一致 (幂等).
    local pbuf_inits=(
        "$BUILD_DIR/package/kernel/mac80211/files/qca-nss-pbuf.init"
        "$BUILD_DIR/package/qca-nss/qca-nss-pbuf/files/qca-nss-pbuf.init"
    )
    local pbuf_init found=0
    for pbuf_init in "${pbuf_inits[@]}"; do
        if [ -f "$pbuf_init" ]; then
            found=1
            sed -i 's/governor="schedutil"/governor="performance"/g' "$pbuf_init"
        fi
    done
    # 新 NSS 架构已无 qca-nss-pbuf; 调速器改由 custom_task 每次开机设置 (见 set_custom_task)
    if [ "$found" = "0" ]; then
        echo "提示: 未找到 qca-nss-pbuf.init (新 NSS 架构已移除), 跳过 pbuf 调速器修正"
    fi
}

# 固件身份: OTA (wrt-update) 靠它确定查哪个 model 的 Release、与最新版比日期
set_wrt_release() {
    local dir="$BUILD_DIR/package/base-files/files/etc"
    mkdir -p "$dir"
    {
        echo "WRT_MODEL=\"${BUILD_DEVICE:-unknown}\""
        echo "WRT_BUILD_DATE=\"${BUILD_DATE:-$(TZ=UTC-8 date +%y.%m.%d_%H.%M.%S)}\""
    } > "$dir/wrt-release"
}

set_build_signature() {
    local file="$BUILD_DIR/feeds/luci/modules/luci-mod-status/htdocs/luci-static/resources/view/status/include/10_system.js"
    if [ -d "$(dirname "$file")" ] && [ -f $file ]; then
        sed -i "s/(\(luciversion || ''\\))/(\1)/g" "$file"
    fi
}

update_nss_diag() {
    local diag_targets=(
        "$BUILD_DIR/target/linux/qualcommax/base-files/sbin/nss_diag.sh"
        "$BUILD_DIR/package/base-files/files/sbin/nss_diag.sh"
        "$BUILD_DIR/package/kernel/mac80211/files/nss_diag.sh"
    )
    local target
    for target in "${diag_targets[@]}"; do
        if [ -d "$(dirname "$target")" ]; then
            install -Dm755 "$BASE_PATH/patches/nss_diag.sh" "$target"
            break
        fi
    done
}

update_menu_location() {
    local samba4_path="$BUILD_DIR/feeds/luci/applications/luci-app-samba4/root/usr/share/luci/menu.d/luci-app-samba4.json"
    if [ -d "$(dirname "$samba4_path")" ] && [ -f "$samba4_path" ]; then
        sed -i 's/nas/services/g' "$samba4_path"
    fi

    local tailscale_path="$BUILD_DIR/feeds/small8/luci-app-tailscale/root/usr/share/luci/menu.d/luci-app-tailscale.json"
    if [ -d "$(dirname "$tailscale_path")" ] && [ -f "$tailscale_path" ]; then
        sed -i 's/services/vpn/g' "$tailscale_path"
    fi
}

fix_compile_coremark() {
    local file="$BUILD_DIR/feeds/packages/utils/coremark/Makefile"
    if [ -d "$(dirname "$file")" ] && [ -f "$file" ]; then
        sed -i 's/mkdir \$/mkdir -p \$/g' "$file"
    fi
}

update_dnsmasq_conf() {
    local file="$BUILD_DIR/package/network/services/dnsmasq/files/dhcp.conf"
    if [ -d "$(dirname "$file")" ] && [ -f "$file" ]; then
        sed -i '/dns_redirect/d' "$file"
    fi
}

add_backup_info_to_sysupgrade() {
    local conf_path="$BUILD_DIR/package/base-files/files/etc/sysupgrade.conf"

    if [ -f "$conf_path" ]; then
        cat >"$conf_path" <<'EOF'
/etc/AdGuardHome.yaml
/etc/easytier
/etc/lucky/
EOF
    fi
}

update_script_priority() {
    local qca_drv_paths=(
        "$BUILD_DIR/package/qca-nss/qca-nss-drv/files/qca-nss-drv.init"
        "$BUILD_DIR/package/feeds/nss_packages/qca-nss-drv/files/qca-nss-drv.init"
    )
    local qca_drv_path found_nss_init=0
    for qca_drv_path in "${qca_drv_paths[@]}"; do
        if [ -f "$qca_drv_path" ]; then
            found_nss_init=1
            # 保持上游启动顺序 (ecm=26, pbuf=27, nss-drv=28): 推迟到 88/89 会让 pbuf 在开机末尾
            # 再 wifi up 一次 (踢客户端、DFS 再 CAC 60s), NSS 绑核/RPS 也随之推迟 (2026-12-13)
        fi
    done

    local pbuf_path="$BUILD_DIR/package/kernel/mac80211/files/qca-nss-pbuf.init"
    if [ -d "${pbuf_path%/*}" ] && [ -f "$pbuf_path" ]; then
        found_nss_init=1
    fi
    # 新 NSS 架构只有 nss-wifi.init (START=19, 需早于网络加载 ath11k), 不应改动其顺序
    if [ "$found_nss_init" = "0" ]; then
        echo "提示: 未找到 qca-nss-drv/qca-nss-pbuf init 脚本 (新 NSS 架构), 跳过其启动顺序调整"
    fi

    local mosdns_paths=(
        "$BUILD_DIR/package/mosdns/luci-app-mosdns/root/etc/init.d/mosdns"
        "$BUILD_DIR/package/feeds/small8/luci-app-mosdns/root/etc/init.d/mosdns"
    )
    local mosdns_path
    for mosdns_path in "${mosdns_paths[@]}"; do
        if [ -d "${mosdns_path%/*}" ] && [ -f "$mosdns_path" ]; then
            sed -i 's/START=.*/START=94/g' "$mosdns_path"
        fi
    done
}

update_mosdns_deconfig() {
    local mosdns_configs=(
        "$BUILD_DIR/package/mosdns/luci-app-mosdns/root/etc/config/mosdns"
        "$BUILD_DIR/feeds/small8/luci-app-mosdns/root/etc/config/mosdns"
    )
    local mosdns_conf
    for mosdns_conf in "${mosdns_configs[@]}"; do
        if [ -d "${mosdns_conf%/*}" ] && [ -f "$mosdns_conf" ]; then
            sed -i 's/8000/300/g' "$mosdns_conf"
            sed -i 's/5335/5336/g' "$mosdns_conf"
        fi
    done
}


update_oaf_deconfig() {
    local conf_path="$BUILD_DIR/feeds/small8/open-app-filter/files/appfilter.config"
    local uci_def="$BUILD_DIR/feeds/small8/luci-app-oaf/root/etc/uci-defaults/94_feature_3.0"
    local disable_path="$BUILD_DIR/feeds/small8/luci-app-oaf/root/etc/uci-defaults/99_disable_oaf"

    if [ -d "${conf_path%/*}" ] && [ -f "$conf_path" ]; then
        sed -i \
            -e "s/record_enable '1'/record_enable '0'/g" \
            -e "s/disable_hnat '1'/disable_hnat '0'/g" \
            -e "s/auto_load_engine '1'/auto_load_engine '0'/g" \
            "$conf_path"
    fi

    if [ -d "${uci_def%/*}" ] && [ -f "$uci_def" ]; then
        sed -i '/\(disable_hnat\|auto_load_engine\)/d' "$uci_def"

        cat >"$disable_path" <<-EOF
#!/bin/sh
[ "\$(uci get appfilter.global.enable 2>/dev/null)" = "0" ] && {
    /etc/init.d/appfilter disable
    /etc/init.d/appfilter stop
}
EOF
        chmod +x "$disable_path"
    fi
}

update_geoip() {
    local geodata_paths=(
        "$BUILD_DIR/package/v2ray-geodata/Makefile"
        "$BUILD_DIR/package/feeds/small8/v2ray-geodata/Makefile"
    )
    local geodata_path
    for geodata_path in "${geodata_paths[@]}"; do
        if [ ! -d "${geodata_path%/*}" ] || [ ! -f "$geodata_path" ]; then
            continue
        fi
        local GEOIP_VER=$(awk -F"=" '/GEOIP_VER:=/ {print $NF}' $geodata_path | grep -oE "[0-9]{1,}")
        if [ -n "$GEOIP_VER" ]; then
            local base_url="https://github.com/v2fly/geoip/releases/download/${GEOIP_VER}"
            # 先下载到临时文件再解析: 原来 $(wget | awk) 的退出码取自 awk, wget 失败时检测不到
            local sha_tmp
            sha_tmp=$(mktemp)
            local old_SHA256
            if ! wget -qO "$sha_tmp" "$base_url/geoip.dat.sha256sum"; then
                echo "警告：从 $base_url/geoip.dat.sha256sum 获取旧的 geoip.dat 校验和失败，保留上游 geoip.dat 继续构建" >&2
                rm -f "$sha_tmp"
                # 只警告不中止构建: 保留上游原 geoip.dat
                continue
            fi
            old_SHA256=$(awk '{print $1}' "$sha_tmp")
            local new_SHA256
            if ! wget -qO "$sha_tmp" "$base_url/geoip-only-cn-private.dat.sha256sum"; then
                echo "警告：从 $base_url/geoip-only-cn-private.dat.sha256sum 获取新的 geoip-only-cn-private.dat 校验和失败，保留上游 geoip.dat 继续构建" >&2
                rm -f "$sha_tmp"
                # 只警告不中止构建: 保留上游原 geoip.dat
                continue
            fi
            new_SHA256=$(awk '{print $1}' "$sha_tmp")
            rm -f "$sha_tmp"
            if [ -n "$old_SHA256" ] && [ -n "$new_SHA256" ]; then
                if grep -q "$old_SHA256" "$geodata_path"; then
                    sed -i "s|=geoip.dat|=geoip-only-cn-private.dat|g" "$geodata_path"
                    sed -i "s/$old_SHA256/$new_SHA256/g" "$geodata_path"
                fi
            fi
        fi
    done
}

fix_shadowsocksr_libev_gcc15() {
    # GCC 14+ 把 -Wincompatible-pointer-types 默认当错误; small8 的 ss-check (src/server/check.c)
    # 用 void alarm_func() 作 SIGALRM 处理函数, 工具链升到 gcc-15 后整包编译失败 (非 IPQ60XX 机型全挂)
    local pkg_dir="$BUILD_DIR/feeds/small8/shadowsocksr-libev"
    local check_c="$pkg_dir/src/server/check.c"
    if [ -f "$check_c" ]; then
        sed -i 's/^static void alarm_func()[[:space:]]*$/static void alarm_func(int sig)/' "$check_c"
    fi
    # 兜底: 源码再有同类写法时只降为警告
    if [ -f "$pkg_dir/Makefile" ] && ! grep -q 'Wno-error=incompatible-pointer-types' "$pkg_dir/Makefile"; then
        echo 'TARGET_CFLAGS += -Wno-error=incompatible-pointer-types' >>"$pkg_dir/Makefile"
    fi
}

fix_rust_compile_error() {
    # 默认保留上游 download-ci-llvm=true (下载预编译 LLVM), 避免从源码编译整套 LLVM (1~2 小时 + 大量磁盘)。
    # 仅当 CI 版 LLVM 下载/链接失败时, 设置环境变量 RUST_BUILD_LLVM=1 回退到源码编译。
    if [[ "${RUST_BUILD_LLVM:-0}" == "1" ]] && [ -f "$BUILD_DIR/feeds/packages/lang/rust/Makefile" ]; then
        log_warn "RUST_BUILD_LLVM=1: Rust 将从源码编译 LLVM, 编译时间会显著增加。"
        sed -i 's/download-ci-llvm=true/download-ci-llvm=false/g' "$BUILD_DIR/feeds/packages/lang/rust/Makefile"
    fi
}

inject_gomem_procd_env() {
    # procd 直接托管的 Go 服务不继承 init 脚本 shell 的环境变量, 必须经 procd_set_param env 传入。
    # rc.common 已 source /etc/gomem.conf, 这里把变量写进各服务的 procd env (亚瑟 512MB 上 OOM 主要来源)。
    local f
    local gomem_env
    while IFS= read -r f; do
        # 代理核心用 GOMEMLIMIT; mosdns/lucky/AdGuardHome 用较小的 GOMEMLIMIT_SMALL (991 按内存分档写入)
        case "$f" in
            *sing-box*|*xray*) gomem_env='GOMEMLIMIT="$GOMEMLIMIT" GOGC="$GOGC"' ;;
            *) gomem_env='GOMEMLIMIT="${GOMEMLIMIT_SMALL:-$GOMEMLIMIT}" GOGC="$GOGC"' ;;
        esac
        grep -q 'USE_PROCD=1' "$f" || continue
        grep -q 'GOMEMLIMIT' "$f" && continue
        if grep -qE '^[[:space:]]*procd_set_param env ' "$f"; then
            sed -i -E "0,/^([[:space:]]*procd_set_param env .*)$/s//\\1 ${gomem_env}/" "$f"
        elif grep -qE '^[[:space:]]*procd_set_param command' "$f"; then
            sed -i -E "0,/^([[:space:]]*)(procd_set_param command.*)$/s//\\1\\2\\n\\1procd_set_param env ${gomem_env}/" "$f"
        else
            continue
        fi
        log_info "已为 procd 服务注入 GOMEMLIMIT: ${f#$BUILD_DIR/}"
    done < <(find "$BUILD_DIR/package" "$BUILD_DIR/feeds" -type f \( \
        -path '*/init.d/mosdns' -o -name 'mosdns.init' -o \
        -path '*/init.d/lucky' -o -name 'lucky.init' -o \
        -path '*/init.d/sing-box' -o -name 'sing-box.init' -o \
        -path '*/init.d/xray' -o -name 'xray.init' -o \
        -path '*/init.d/adguardhome' -o -name 'adguardhome.init' \) 2>/dev/null)
}

export_gomem_for_services() {
    # /etc/environment 与 /etc/profile 不会被 procd 启动的服务读取。
    # 在 rc.common 开头导出 GOMEMLIMIT/GOGC, 让 init 脚本 shell 拉起的 Go 进程
    # (PassWall/SSR-Plus/OpenClash 启动的 xray、sing-box、mihomo 等) 继承内存上限。
    local rc_common="$BUILD_DIR/package/base-files/files/etc/rc.common"
    [ -f "$rc_common" ] || return 0
    grep -q "gomem.conf" "$rc_common" && return 0
    sed -i '1a [ -f /etc/gomem.conf ] && . /etc/gomem.conf && export GOMEMLIMIT GOGC' "$rc_common"
}

fix_easytier_lua() {
    local file_path="$BUILD_DIR/package/feeds/small8/luci-app-easytier/luasrc/model/cbi/easytier.lua"
    if [ -f "$file_path" ]; then
        sed -i 's/util.pcdata/xml.pcdata/g' "$file_path"
    fi
}

fix_easytier_mk() {
    local mk_path="$BUILD_DIR/feeds/small8/luci-app-easytier/easytier/Makefile"
    if [ -f "$mk_path" ]; then
        sed -i 's/!@(mips||mipsel)/!TARGET_mips \&\& !TARGET_mipsel/g' "$mk_path"
    fi
}

update_nginx_ubus_module() {
    local makefile_path="$BUILD_DIR/feeds/packages/net/nginx/Makefile"
    local source_date="2024-03-02"
    local source_version="564fa3e9c2b04ea298ea659b793480415da26415"
    local mirror_hash="92c9ab94d88a2fe8d7d1e8a15d15cfc4d529fdc357ed96d22b65d5da3dd24d7f"

    if [ -f "$makefile_path" ]; then
        sed -i "s/SOURCE_DATE:=2020-09-06/SOURCE_DATE:=$source_date/g" "$makefile_path"
        sed -i "s/SOURCE_VERSION:=b2d7260dcb428b2fb65540edb28d7538602b4a26/SOURCE_VERSION:=$source_version/g" "$makefile_path"
        sed -i "s/MIRROR_HASH:=515bb9d355ad80916f594046a45c190a68fb6554d6795a54ca15cab8bdd12fda/MIRROR_HASH:=$mirror_hash/g" "$makefile_path"
        echo "已更新 nginx-mod-ubus 模块的 SOURCE_DATE, SOURCE_VERSION 和 MIRROR_HASH。"
    else
        echo "错误：未找到 $makefile_path 文件，无法更新 nginx-mod-ubus 模块。" >&2
    fi
}

fix_openssl_ktls() {
    local config_in="$BUILD_DIR/package/libs/openssl/Config.in"
    if [ -f "$config_in" ]; then
        echo "正在更新 OpenSSL kTLS 配置..."
        sed -i 's/select PACKAGE_kmod-tls/depends on PACKAGE_kmod-tls/g' "$config_in"
        sed -i '/depends on PACKAGE_kmod-tls/a\\tdefault y if PACKAGE_kmod-tls' "$config_in"
    fi
}

fix_opkg_check() {
    local patch_file="$BASE_PATH/patches/001-fix-provides-version-parsing.patch"
    local opkg_dir="$BUILD_DIR/package/system/opkg"
    # opkg 自身的补丁, APK 构建用不到
    if build_uses_apk; then
        echo "提示: 本次构建使用 APK, 跳过 opkg 补丁"
        return 0
    fi
    if [ -f "$patch_file" ]; then
        install -Dm644 "$patch_file" "$opkg_dir/patches/001-fix-provides-version-parsing.patch"
    fi
}

install_pbr_cmcc() {
    local pbr_pkg_dir="$BUILD_DIR/package/feeds/packages/pbr"
    local pbr_dir="$pbr_pkg_dir/files/usr/share/pbr"
    local pbr_conf="$pbr_pkg_dir/files/etc/config/pbr"
    local pbr_makefile="$pbr_pkg_dir/Makefile"

    if [ -d "$pbr_pkg_dir" ]; then
        echo "正在安装 PBR CMCC 配置文件..."
        install -Dm644 "$BASE_PATH/patches/pbr.user.cmcc" "$pbr_dir/pbr.user.cmcc"
        install -Dm644 "$BASE_PATH/patches/pbr.user.cmcc6" "$pbr_dir/pbr.user.cmcc6"

        if [ -f "$pbr_makefile" ]; then
            if ! grep -q "pbr.user.cmcc" "$pbr_makefile"; then
                echo "正在修改 PBR Makefile 添加安装规则..."
                sed -i '/pbr.user.netflix.*\$(1)/a\
	$(INSTALL_DATA) ./files/usr/share/pbr/pbr.user.cmcc $(1)/usr/share/pbr/pbr.user.cmcc\
	$(INSTALL_DATA) ./files/usr/share/pbr/pbr.user.cmcc6 $(1)/usr/share/pbr/pbr.user.cmcc6' "$pbr_makefile"
            fi
        fi
    fi

    if [ -f "$pbr_conf" ]; then
        if ! grep -q "pbr.user.cmcc" "$pbr_conf"; then
            echo "正在添加 PBR CMCC 配置条目..."
            sed -i "/option path '\/usr\/share\/pbr\/pbr.user.netflix'/,/option enabled '0'/{
                /option enabled '0'/a\\
\\
config include\\
	option path '/usr/share/pbr/pbr.user.cmcc'\\
	option enabled '0'\\
\\
config include\\
	option path '/usr/share/pbr/pbr.user.cmcc6'\\
	option enabled '0'
            }" "$pbr_conf"
        fi
    fi
}

fix_pbr_ip_forward() {
    local pbr_pkg_dir="$BUILD_DIR/package/feeds/packages/pbr"
    local pbr_init_script="$pbr_pkg_dir/files/etc/init.d/pbr"

    if [ ! -d "$pbr_pkg_dir" ]; then
        echo "PBR package directory not found: $pbr_pkg_dir"
        return 1
    fi

    if [ ! -f "$pbr_init_script" ]; then
        echo "PBR init script not found: $pbr_init_script"
        return 1
    fi

    # Check if fix is already applied (enabled check already present)
    if grep -q '\[ -n "$enabled" \] && \[ -n "$strict_enforcement" \]' "$pbr_init_script"; then
        echo "PBR IP Forward fix already applied"
        return 0
    fi

    # Check if the original pattern exists that needs fixing
    if ! grep -q '\[ -n "$strict_enforcement" \] && \[ "$(cat /proc/sys/net/ipv4/ip_forward)"' "$pbr_init_script"; then
        echo "PBR IP Forward: 未找到需要修复的代码，可能上游已修复或此版本无此问题"
        return 0
    fi

    echo "正在应用 PBR IP Forward 修复..."
    # Fix: Add enabled check before strict_enforcement check
    # Original: if [ -n "$strict_enforcement" ] && [ "$(cat /proc/sys/net/ipv4/ip_forward)" != "0" ]; then
    # Fixed:   if [ -n "$enabled" ] && [ -n "$strict_enforcement" ] && [ "$(cat /proc/sys/net/ipv4/ip_forward)" != "0" ]; then
    sed -i 's/\[ -n "\$strict_enforcement" \] && \[ "\$(cat \/proc\/sys\/net\/ipv4\/ip_forward)"/\[ -n "\$enabled" \] \&\& \[ -n "\$strict_enforcement" \] \&\& \[ "\$(cat \/proc\/sys\/net\/ipv4\/ip_forward)"/' "$pbr_init_script"
    
    if grep -q '\[ -n "$enabled" \] && \[ -n "$strict_enforcement" \]' "$pbr_init_script"; then
        echo "PBR IP Forward 修复应用成功"
        return 0
    else
        echo "修复应用失败：未找到预期的修复内容"
        return 1
    fi
}

fix_quectel_cm() {
    local makefile_path="$BUILD_DIR/package/feeds/packages/quectel-cm/Makefile"
    local cmake_patch_path="$BUILD_DIR/package/feeds/packages/quectel-cm/patches/020-cmake.patch"

    if [ -f "$makefile_path" ]; then
        echo "正在修复 quectel-cm Makefile..."

        sed -i '/^PKG_SOURCE:=/d' "$makefile_path"
        sed -i '/^PKG_SOURCE_URL:=@IMMORTALWRT/d' "$makefile_path"
        sed -i '/^PKG_HASH:=/d' "$makefile_path"

        sed -i '/^PKG_RELEASE:=/a\
\
PKG_SOURCE_PROTO:=git\
PKG_SOURCE_URL:=https://github.com/Carton32/quectel-CM.git\
PKG_SOURCE_VERSION:=$(PKG_VERSION)\
PKG_MIRROR_HASH:=skip' "$makefile_path"

        sed -i 's/^PKG_RELEASE:=2$/PKG_RELEASE:=3/' "$makefile_path"

        echo "quectel-cm Makefile 修复完成。"
    fi

    if [ -f "$cmake_patch_path" ]; then
        sed -i 's/-cmake_minimum_required(VERSION 2\.4)$/-cmake_minimum_required(VERSION 2.4) /' "$cmake_patch_path"
        sed -i 's/project(quectel-CM)$/project(quectel-CM) /' "$cmake_patch_path"
    fi
}

set_nginx_default_config() {
    local nginx_config_path="$BUILD_DIR/feeds/packages/net/nginx-util/files/nginx.config"
    if [ -f "$nginx_config_path" ]; then
        cat >"$nginx_config_path" <<EOF
config main 'global'
        option uci_enable 'true'

config server '_lan'
        list listen '443 ssl default_server'
        list listen '[::]:443 ssl default_server'
        option server_name '_lan'
        list include 'restrict_locally'
        list include 'conf.d/*.locations'
        option uci_manage_ssl 'self-signed'
        option ssl_certificate '/etc/nginx/conf.d/_lan.crt'
        option ssl_certificate_key '/etc/nginx/conf.d/_lan.key'
        option ssl_session_cache 'shared:SSL:32k'
        option ssl_session_timeout '64m'
        option access_log 'off; # logd openwrt'

config server 'http_only'
        list listen '80'
        list listen '[::]:80'
        option server_name 'http_only'
        list include 'conf.d/*.locations'
        option access_log 'off; # logd openwrt'
EOF
    fi

    local nginx_template="$BUILD_DIR/feeds/packages/net/nginx-util/files/uci.conf.template"
    if [ -f "$nginx_template" ]; then
        if ! grep -q "client_body_in_file_only clean;" "$nginx_template"; then
            sed -i "/client_max_body_size 128M;/a\\
\tclient_body_in_file_only clean;\\
\tclient_body_temp_path /mnt/tmp;" "$nginx_template"
        fi
    fi

    local luci_support_script="$BUILD_DIR/feeds/packages/net/nginx/files-luci-support/60_nginx-luci-support"

    if [ -f "$luci_support_script" ]; then
        if ! grep -q "client_body_in_file_only off;" "$luci_support_script"; then
            echo "正在为 Nginx ubus location 配置应用修复..."
            sed -i "/ubus_parallel_req 2;/a\\        client_body_in_file_only off;\\n        client_max_body_size 1M;" "$luci_support_script"
        fi
    fi
}

update_uwsgi_limit_as() {
    local cgi_io_ini="$BUILD_DIR/feeds/packages/net/uwsgi/files-luci-support/luci-cgi_io.ini"
    local webui_ini="$BUILD_DIR/feeds/packages/net/uwsgi/files-luci-support/luci-webui.ini"

    if [ -f "$cgi_io_ini" ]; then
        sed -i 's/^limit-as = .*/limit-as = 8192/g' "$cgi_io_ini"
    fi

    if [ -f "$webui_ini" ]; then
        sed -i 's/^limit-as = .*/limit-as = 8192/g' "$webui_ini"
    fi
}

remove_tweaked_packages() {
    local target_mk="$BUILD_DIR/include/target.mk"
    if [ -f "$target_mk" ]; then
        if grep -q "^DEFAULT_PACKAGES += \$(DEFAULT_PACKAGES.tweak)" "$target_mk"; then
            sed -i 's/DEFAULT_PACKAGES += $(DEFAULT_PACKAGES.tweak)/# DEFAULT_PACKAGES += $(DEFAULT_PACKAGES.tweak)/g' "$target_mk"
        fi
    fi
}

fix_kmod_nf_ipt_file_clash() {
    # 修复 kmod-nf-ipt 与 kmod-iptables 在内核 6.18+ 中的文件冲突
    # 两个包都提供 ip_tables.ko 和 x_tables.ko，导致 opkg 安装失败 (Error 255)
    # 受影响的包链: kmod-oaf, kmod-nf-ipt6, kmod-nft-compat 等
    # 仅 opkg 构建需要 (--force-overwrite 是 opkg 参数); APK 构建跳过
    if build_uses_apk; then
        echo "提示: 本次构建使用 APK, 跳过 opkg --force-overwrite 修正"
        return 0
    fi
    local ipkg_mk="$BUILD_DIR/include/package-ipkg.mk"
    if [ -f "$ipkg_mk" ]; then
        if ! grep -q 'force-overwrite' "$ipkg_mk"; then
            echo "正在修复 kmod-nf-ipt 与 kmod-iptables 文件冲突 (添加 --force-overwrite)..."
            sed -i 's/--force-depends/--force-depends --force-overwrite/g' "$ipkg_mk"
        fi
    fi

    local pkg_mk="$BUILD_DIR/package/Makefile"
    if [ -f "$pkg_mk" ]; then
        if ! grep -q '\-\-force-overwrite' "$pkg_mk"; then
            echo "正在修复 package/Makefile 的 rootfs 安装冲突..."
            sed -i 's/$(OPKG) install /$(OPKG) install --force-overwrite /g' "$pkg_mk"
            sed -i 's/$(call opkg,$(TARGET_DIR)) install /$(call opkg,$(TARGET_DIR)) install --force-overwrite /g' "$pkg_mk"
        fi
    fi

    local rootfs_mk="$BUILD_DIR/include/rootfs.mk"
    if [ -f "$rootfs_mk" ]; then
        if ! grep -q '\-\-force-overwrite' "$rootfs_mk"; then
            sed -i 's/$(OPKG) install /$(OPKG) install --force-overwrite /g' "$rootfs_mk"
            sed -i 's/$(call opkg,$(TARGET_DIR)) install /$(call opkg,$(TARGET_DIR)) install --force-overwrite /g' "$rootfs_mk"
            sed -i 's/--force-postinstall/--force-postinstall --force-overwrite/g' "$rootfs_mk"
        fi
    fi
}

add_ath11k_csa_group_keys_fix() {
    # 上游 ath-next 补丁(2026-11-29): 信道切换(含 DFS 雷达跳频)后重设组密钥,
    # 修复换信道 + GTK 轮换后新连接的设备收不到广播(DHCP/ARP)的问题。
    # 新版 VIKINGYFY 用 patches/ath11k-nss; 旧版用 patches/nss/ath11k (上下文不同, 用 legacy 版);
    # openwrt-ppe-nss (ppenss) 用 patches/nss-wifi, 新版补丁可原样使用。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    local dst src
    if grep -rq "set the group keys again after a channel switch" "$mac_patches" 2>/dev/null; then
        echo "ath11k 换信道组密钥修复已存在于上游补丁, 跳过"
        return 0
    fi
    if [ -d "$mac_patches/ath11k-nss" ]; then
        dst="$mac_patches/ath11k-nss"
        src="$BASE_PATH/patches/999-990-ath11k-set-group-keys-after-channel-switch.patch"
    elif [ -d "$mac_patches/nss/ath11k" ]; then
        dst="$mac_patches/nss/ath11k"
        src="$BASE_PATH/patches/999-990-ath11k-set-group-keys-after-channel-switch-legacy-nss.patch"
    elif [ -d "$mac_patches/nss-wifi" ]; then
        dst="$mac_patches/nss-wifi"
        src="$BASE_PATH/patches/999-990-ath11k-set-group-keys-after-channel-switch.patch"
    else
        echo "警告: 未找到 ath11k NSS 补丁目录, 跳过换信道组密钥修复" >&2
        return 0
    fi
    echo "正在添加 ath11k 换信道后重设组密钥补丁 -> $dst"
    install -m 0644 "$src" "$dst/999-990-ath11k-set-group-keys-after-channel-switch.patch"
}

add_ath11k_recovery_country_fix() {
    # 上游 ath-next 补丁(2026-12-08): IPQ6018/IPQ8074/QCN9074 无线固件崩溃恢复后
    # 会退回默认国家码, 而 iw reg get 仍显示原国家, 可能导致 160MHz/DFS 信道受限。
    # 已合入 OpenWrt PR #26161 的两个后续(2026-12-28):
    #   1) 重启的 radio 在 mac_op_start 里、信道列表和 vdev 之前就发国家码,
    #      否则 DFS 信道 vdev start 报 invalid regdomain, AP 不上线;
    #   2) 固件回报的规则与已注册的相同则不再注册, 否则 cfg80211 要求重新 CAC,
    #      约一分钟后把 DFS 信道上的 AP 停掉。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    local dst
    # 上游补丁 Subject 会折行, 只匹配首行能容下的前半句
    if grep -rq "set the country again after a" "$mac_patches" 2>/dev/null; then
        echo "ath11k 固件恢复后重设国家码修复已存在于上游补丁, 跳过"
        # c369583c 原标题为 "...before the APs of a restarted radio", 本仓库合并版写作 "...before the vdevs"
        if ! grep -rq "do not register unchanged regulatory" "$mac_patches" 2>/dev/null ||
            ! grep -rqE "set the country before the (vdevs|APs)" "$mac_patches" 2>/dev/null; then
            echo "警告: 上游缺少 PR #26161 的 DFS 后续补丁, 固件恢复后 DFS 信道 AP 可能不上线或被停" >&2
        fi
        return 0
    fi
    # 上下文依赖 ath11k-nss/925 之后的 reconfig_complete, 放在 NSS 补丁目录末尾 (999-991);
    # ppenss 的 nss-wifi 栈上同一补丁可原样应用 (已按 backports 7.2 全量验证)
    if [ -d "$mac_patches/ath11k-nss" ]; then
        dst="$mac_patches/ath11k-nss"
    elif [ -d "$mac_patches/nss/ath11k" ]; then
        dst="$mac_patches/nss/ath11k"
    elif [ -d "$mac_patches/nss-wifi" ]; then
        dst="$mac_patches/nss-wifi"
    else
        echo "警告: 未找到 ath11k NSS 补丁目录, 跳过固件恢复国家码修复" >&2
        return 0
    fi
    echo "正在添加 ath11k 固件恢复后重设国家码补丁 -> $dst"
    install -m 0644 "$BASE_PATH/patches/999-991-ath11k-set-country-again-after-firmware-recovery.patch" \
        "$dst/999-991-ath11k-set-country-again-after-firmware-recovery.patch"
}

add_ath11k_rx_skb_leak_fix() {
    # OpenWrt PR #24713 (2026-08, 12-28 仍有 512MB 实测): mon status 与 CE rx 环形缓冲改用 alloc_skb,
    # 避免 page_frag 32KB 块被长期占住, 512MB 机型 MemAvailable 每天掉 80-490MB 直到 OOM。
    # rx refill 环已由上游 0992-03 改为 page pool/alloc_skb, 本补丁只改剩下两处。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    if grep -rq "use kmalloc-backed skbs for rx ring buffers" "$mac_patches" 2>/dev/null; then
        echo "ath11k RX 缓冲 page_frag 泄漏修复已存在于上游补丁, 跳过"
        return 0
    fi
    # 上下文基于新版 ath11k-nss 补丁栈; 旧版 nss/ath11k 未验证, 不打。
    # ppenss (nss-wifi) 的 rx refill 环仍是 dev_alloc_skb, 用含三处改动的 -ppenss 版。
    local dst src
    if [ -d "$mac_patches/ath11k-nss" ]; then
        dst="$mac_patches/ath11k-nss"
        src="$BASE_PATH/patches/999-992-ath11k-use-kmalloc-backed-skbs-for-rx-ring-buffers.patch"
    elif [ -d "$mac_patches/nss-wifi" ]; then
        dst="$mac_patches/nss-wifi"
        src="$BASE_PATH/patches/999-992-ath11k-use-kmalloc-backed-skbs-for-rx-ring-buffers-ppenss.patch"
    else
        echo "提示: 未找到 ath11k-nss/nss-wifi 补丁目录, 跳过 RX 缓冲泄漏修复"
        return 0
    fi
    echo "正在添加 ath11k RX 缓冲 page_frag 泄漏修复 -> $dst"
    install -m 0644 "$src" "$dst/999-992-ath11k-use-kmalloc-backed-skbs-for-rx-ring-buffers.patch"
}

add_ath11k_defrag_tailroom_fix() {
    # ath11k 列表 2027-01-01 (Fixes 243874c64c81, Cc stable): RX 分片重组的 tailroom 判断多算了
    # DP_RX_BUFFER_SIZE (2048), 首片很短而后续分片合计超过约 2KB 时 skb_put_data 越界, skb_over_panic 重启。
    # 分片大小由对端决定 (AP 模式下是连上来的终端), 改动只有一行, 两套 NSS 补丁栈原样可用;
    # 与 990-992 一致只放 NSS 目录, 非 NSS 机型不动。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    local dst
    if grep -rq "Fix the tailroom check when reassembling" "$mac_patches" 2>/dev/null; then
        echo "ath11k 分片重组 tailroom 修复已存在于上游补丁, 跳过"
        return 0
    fi
    if [ -d "$mac_patches/ath11k-nss" ]; then
        dst="$mac_patches/ath11k-nss"
    elif [ -d "$mac_patches/nss-wifi" ]; then
        dst="$mac_patches/nss-wifi"
    else
        echo "提示: 未找到 ath11k-nss/nss-wifi 补丁目录, 跳过分片重组 tailroom 修复"
        return 0
    fi
    echo "正在添加 ath11k 分片重组 tailroom 修复 -> $dst"
    install -m 0644 "$BASE_PATH/patches/999-993-ath11k-fix-the-tailroom-check-when-reassembling-rx-fragments.patch" \
        "$dst/999-993-ath11k-fix-the-tailroom-check-when-reassembling-rx-fragments.patch"
}

add_ath11k_lazy_monitor_buffers() {
    # OpenWrt PR #27480 / ath11k 列表 v2 (2026-12-13, 12-30 ping): RXDMA monitor 缓冲环 (每 radio 4096 个 skb)
    # 推迟到真正开 monitor 接口时再填充, 不开 monitor 空闲省约 36.8MB, 亚瑟 512MB 受益。
    # ath11k-nss 栈的 RX 环用 bufs[]/free_ids 表而非 IDR, 用移植版; ppenss (nss-wifi) 仍是 IDR, 用 -ppenss 版。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    local dst src
    if grep -rq "allocate RXDMA monitor buffers lazily" "$mac_patches" 2>/dev/null; then
        echo "ath11k RXDMA monitor 缓冲懒分配已存在于上游补丁, 跳过"
        return 0
    fi
    if [ -d "$mac_patches/ath11k-nss" ]; then
        dst="$mac_patches/ath11k-nss"
        src="$BASE_PATH/patches/999-994-ath11k-allocate-rxdma-monitor-buffers-lazily.patch"
    elif [ -d "$mac_patches/nss-wifi" ]; then
        dst="$mac_patches/nss-wifi"
        src="$BASE_PATH/patches/999-994-ath11k-allocate-rxdma-monitor-buffers-lazily-ppenss.patch"
    else
        echo "提示: 未找到 ath11k-nss/nss-wifi 补丁目录, 跳过 RXDMA monitor 缓冲懒分配"
        return 0
    fi
    echo "正在添加 ath11k RXDMA monitor 缓冲懒分配 -> $dst"
    install -m 0644 "$src" "$dst/999-994-ath11k-allocate-rxdma-monitor-buffers-lazily.patch"
}

fix_ath11k_nss_timer_api() {
    # 新版 VIKINGYFY 的 ath11k NSS 补丁在 patches/ath11k-nss, 旧版在 patches/nss/ath11k; 两处都兼容。
    local mac_patches="$BUILD_DIR/package/kernel/mac80211/patches"
    local patch_dir found_dir=0
    for patch_dir in "$mac_patches/ath11k-nss" "$mac_patches/nss/ath11k"; do
        [ -d "$patch_dir" ] || continue
        found_dir=1
        if ! grep -rqE 'from_timer\(|del_timer_sync\(' "$patch_dir" --include='*.patch'; then
            echo "提示: $patch_dir 中未使用旧定时器 API, 无需修正"
            continue
        fi
        echo "正在修复 ath11k NSS 补丁在高版本内核的定时器 API 兼容性: $patch_dir"
        find "$patch_dir" -type f -name "*.patch" -exec sed -i 's/from_timer(/timer_container_of(/g' {} +
        find "$patch_dir" -type f -name "*.patch" -exec sed -i 's/del_timer_sync(/timer_delete_sync(/g' {} +
    done
    if [ "$found_dir" = "0" ]; then
        echo "提示: 未找到 ath11k NSS 补丁目录, 跳过定时器 API 修正"
    fi
}
