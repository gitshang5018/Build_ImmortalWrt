#!/usr/bin/env bash

cleanup_tmp_dir() {
    local tmp_dir="$1"
    local retry_index

    [ -n "$tmp_dir" ] && [ -e "$tmp_dir" ] || return 0

    for retry_index in 1 2 3; do
        rm -rf "$tmp_dir" 2>/dev/null && return 0
        sleep 1
    done

    log_info "Skip stale temporary directory cleanup: $tmp_dir"
    return 0
}

git_no_maintenance() {
    git -c gc.auto=0 -c maintenance.auto=false "$@"
}

remove_unwanted_packages() {
    local luci_packages=(
        "luci-app-passwall" "luci-app-ddns-go" "luci-app-rclone"
        "luci-app-vssr" "luci-app-daed" "luci-app-dae" "luci-app-alist" "luci-app-homeproxy"
        "luci-app-haproxy-tcp" "luci-app-mihomo" "luci-app-appfilter"
        "luci-app-msd_lite" "luci-app-adguardhome" "luci-app-openclash"
    )
    local packages_net=(
        "haproxy" "xray-core" "xray-plugin" "dns2socks" "alist" "hysteria"
        "mosdns" "adguardhome" "ddns-go" "naiveproxy" "shadowsocks-rust"
        "sing-box" "v2ray-core" "v2ray-geodata" "v2ray-plugin" "tuic-client"
        "chinadns-ng" "ipt2socks" "tcping" "trojan-plus" "simple-obfs" "shadowsocksr-libev"
        "dae" "daed" "mihomo" "geoview" "tailscale" "open-app-filter" "msd_lite"
    )
    local packages_utils=(
        "cups"
    )
    local small8_packages=(
        "ppp" "firewall" "dae" "daed" "daed-next" "libnftnl" "nftables" "dnsmasq" "luci-app-alist"
        "alist" "opkg" "smartdns" "luci-app-smartdns" "easytier"
        "v2ray-geodata" "v2dat" "mosdns" "luci-app-mosdns" "luci-app-openclash"
    )

    for pkg in "${luci_packages[@]}"; do
        if [[ -d ./feeds/luci/applications/$pkg ]]; then
            \rm -rf ./feeds/luci/applications/$pkg
        fi
        if [[ -d ./feeds/luci/themes/$pkg ]]; then
            \rm -rf ./feeds/luci/themes/$pkg
        fi
    done

    for pkg in "${packages_net[@]}"; do
        # small8 已无 haproxy 包, 删 packages 版只会让 proxy_lite 的
        # CONFIG_PACKAGE_haproxy=y 被 defconfig 丢弃 (ppenss 首编 run
        # 52741592993 唯一丢弃项, immwrt 版同样一直缺席)。ppenss 保留
        # packages 版 haproxy; 其他型号维持原行为不变。
        if [[ "$pkg" == "haproxy" && "${BUILD_DEVICE:-}" == "jdcloud_ipq60xx_ppenss" ]]; then
            continue
        fi
        if [[ -d ./feeds/packages/net/$pkg ]]; then
            \rm -rf ./feeds/packages/net/$pkg
        fi
    done

    for pkg in "${packages_utils[@]}"; do
        if [[ -d ./feeds/packages/utils/$pkg ]]; then
            \rm -rf ./feeds/packages/utils/$pkg
        fi
    done

    for pkg in "${small8_packages[@]}"; do
        if [[ -d ./feeds/small8/$pkg ]]; then
            \rm -rf ./feeds/small8/$pkg
        fi
    done

    if [[ -d ./package/istore ]]; then
        \rm -rf ./package/istore
    fi

    # ppe-nss 树的 99-flow-offload 是首启开启 flow_offloading_hw 的关键脚本, 不能删
    if [[ "${BUILD_DEVICE:-}" != "jdcloud_ipq60xx_ppenss" ]] &&
        [ -d "$BUILD_DIR/target/linux/qualcommax/base-files/etc/uci-defaults" ]; then
        find "$BUILD_DIR/target/linux/qualcommax/base-files/etc/uci-defaults/" -type f -name "99*.sh" -exec rm -f {} +
    fi
}

update_golang() {
    if [[ -d ./feeds/packages/lang/golang ]]; then
        echo "正在更新 golang 软件包..."
        \rm -rf ./feeds/packages/lang/golang
        if ! git clone --depth 1 -b $GOLANG_BRANCH $GOLANG_REPO ./feeds/packages/lang/golang; then
            echo "错误：克隆 golang 仓库 $GOLANG_REPO 失败" >&2
            exit 1
        fi
    fi
}

# 路径可注入, 便于单元测试在假 feeds 树下验证校验逻辑
GOLANG_MK_FILE="${GOLANG_MK_FILE:-./feeds/packages/lang/golang/golang/Makefile}"
FEEDS_SCAN_DIR="${FEEDS_SCAN_DIR:-./feeds}"

# 版本比较: $1 严格小于 $2 时返回 0. 依赖 GNU sort -V (构建机为 Ubuntu).
version_lt() {
    [[ "$1" == "$2" ]] && return 1
    [[ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n1)" == "$1" ]]
}

# 校验 feed 内所有 Go 包的版本要求是否被当前 golang 工具链满足.
#
# 背景: feeds/small8 等第三方 feed 不受本项目控制, 一旦其中某个包的 go.mod 要求的
# Go 版本高于 GOLANG_BRANCH 提供的版本, 由于 OpenWrt 的 golang-build.sh 设置了
# GOTOOLCHAIN=local, go 无法自动拉取新工具链, 会在编译数小时后才以
# "go.mod requires go >= X.Y (running go X.Z)" 失败, 且极易被误判为其他原因.
# 这里在编译前快速失败, 并给出明确的调整指引.
verify_golang_version() {
    if [[ ! -f "$GOLANG_MK_FILE" ]]; then
        log_warn "未找到 $GOLANG_MK_FILE, 跳过 Go 版本校验."
        return 0
    fi

    local cur_major cur_patch cur
    cur_major=$(sed -n 's/^GO_VERSION_MAJOR_MINOR:=//p' "$GOLANG_MK_FILE" | head -n1 | tr -d '[:space:]')
    cur_patch=$(sed -n 's/^GO_VERSION_PATCH:=//p' "$GOLANG_MK_FILE" | head -n1 | tr -d '[:space:]')
    if [[ -z "$cur_major" ]]; then
        log_warn "无法从 $GOLANG_MK_FILE 解析 Go 版本, 跳过校验."
        return 0
    fi
    cur="$cur_major${cur_patch:+.$cur_patch}"

    log_info "校验 feed 内 Go 包的版本要求 (当前工具链 $cur)..."

    local failed=0 go_mod pkg req req_mm toolchain
    while IFS= read -r go_mod; do
        [[ -n "$go_mod" ]] || continue
        pkg="${go_mod#"$FEEDS_SCAN_DIR"/}"
        pkg="${pkg%/go.mod}"

        # go 指令只比较 major.minor, 避免 "1.27.0" 与 "1.27" 被误判为不同版本
        req=$(sed -n 's/^go[[:space:]]\{1,\}\([0-9][0-9.]*\).*$/\1/p' "$go_mod" | head -n1)
        if [[ -n "$req" ]]; then
            req_mm=$(printf '%s' "$req" | cut -d. -f1,2)
            if version_lt "$cur_major" "$req_mm"; then
                log_error "$pkg 要求 go $req, 当前工具链仅 $cur"
                failed=1
            fi
        fi

        toolchain=$(sed -n 's/^toolchain[[:space:]]\{1,\}go\([0-9][0-9.]*\).*$/\1/p' "$go_mod" | head -n1)
        if [[ -n "$toolchain" ]] && version_lt "$cur" "$toolchain"; then
            log_error "$pkg 要求 toolchain go$toolchain, 当前工具链仅 $cur"
            failed=1
        fi
    done < <(find "$FEEDS_SCAN_DIR" -name go.mod -type f -not -path '*/vendor/*' 2>/dev/null)

    if [[ $failed -eq 1 ]]; then
        log_error "Go 版本校验未通过. 请将 wrt_core/update.sh 的 GOLANG_BRANCH 调整到匹配的分支, 或回退对应包的版本."
        exit 1
    fi

    log_success "Go 版本校验通过: 所有 feed 包要求均满足 $cur."
}

update_node() {
    if [[ -d ./feeds/packages/lang/node ]]; then
        echo "正在集成预编译 Node.js 软件包 (锁定为原生 ipk 格式)..."
        \rm -rf ./feeds/packages/lang/node
        # 强制使用 packages-24.10 分支。该分支使用标准的 .ipk 格式，原生兼容 opkg 及标准 tar，
        # 彻底避免了 packages-25.12 分支中 Alpine ADB v3 格式 (.apk) 导致的无法解压问题。
        if ! git clone --depth 1 -b packages-24.10 $NODE_PREBUILT_REPO ./feeds/packages/lang/node; then
            echo "错误：克隆预编译 Node.js 仓库 $NODE_PREBUILT_REPO 失败" >&2
            exit 1
        fi
        echo "Node.js 预编译包已成功切换至兼容模式 (packages-24.10 分支)"
    fi
}

update_mosdns() {
    local mosdns_repo="https://github.com/sbwml/luci-app-mosdns"
    local mosdns_branch="v5"
    local geodata_repo="https://github.com/sbwml/v2ray-geodata"
    local pkg_path
    local search_dir
    local remove_paths=(
        "./package/mosdns"
        "./package/v2ray-geodata"
        "./package/feeds/small8/mosdns"
        "./package/feeds/small8/luci-app-mosdns"
        "./package/feeds/small8/v2ray-geodata"
        "./package/feeds/small8/v2dat"
        "./feeds/small8/mosdns"
        "./feeds/small8/luci-app-mosdns"
        "./feeds/small8/v2ray-geodata"
        "./feeds/small8/v2dat"
        "./feeds/packages/net/mosdns"
        "./feeds/packages/net/v2ray-geodata"
    )

    log_info "切换 MosDNS 到 sbwml/luci-app-mosdns v5..."

    for pkg_path in "${remove_paths[@]}"; do
        if [[ -e "$pkg_path" || -L "$pkg_path" ]]; then
            \rm -rf "$pkg_path"
        fi
    done

    for search_dir in ./feeds ./package; do
        if [[ -d "$search_dir" ]]; then
            find "$search_dir" -type f \( \
                -path "*/v2ray-geodata/Makefile" -o \
                -path "*/v2dat/Makefile" -o \
                -path "*/mosdns/Makefile" -o \
                -path "*/luci-app-mosdns/Makefile" \
            \) -exec \rm -f {} +
        fi
    done

    if ! git clone --depth 1 -b "$mosdns_branch" "$mosdns_repo" ./package/mosdns; then
        log_error "错误：克隆 MosDNS 仓库 $mosdns_repo 失败"
        exit 1
    fi

    if [[ "${BUILD_DEVICE:-}" == "gehua_ghl-r-001_immwrt" ]]; then
        sed -i -E 's/[[:space:]]+\+curl//g; s/[[:space:]]+\+v2ray-geoip//g; s/[[:space:]]+\+v2ray-geosite//g; s/[[:space:]]+\+v2dat//g' ./package/mosdns/luci-app-mosdns/Makefile
        log_info "Gehua 32M profile: stripped MosDNS geodata dependencies."
        log_success "MosDNS 宸插垏鎹㈠埌 sbwml/luci-app-mosdns v5"
        return 0
    fi

    if ! git clone --depth 1 "$geodata_repo" ./package/v2ray-geodata; then
        log_error "错误：克隆 v2ray-geodata 仓库 $geodata_repo 失败"
        exit 1
    fi

    log_success "MosDNS 已切换到 sbwml/luci-app-mosdns v5"
}

install_small8() {
    ./scripts/feeds install -p small8 -f xray-core xray-plugin dns2tcp dns2socks haproxy hysteria \
        naiveproxy shadowsocks-rust sing-box v2ray-core geoview v2ray-plugin \
        tuic-client chinadns-ng ipt2socks tcping trojan-plus simple-obfs shadowsocksr-libev \
        adguardhome luci-app-adguardhome ddns-go \
        luci-app-ddns-go taskd luci-lib-xterm luci-lib-taskd luci-app-cloudflarespeedtest netdata luci-app-netdata \
        lucky luci-app-lucky luci-app-openclash luci-app-ssr-plus luci-app-homeproxy luci-app-unblockneteasemusic luci-app-amlogic \
        tailscale luci-app-tailscale oaf open-app-filter luci-app-oaf easytier luci-app-easytier \
        msd_lite luci-app-msd_lite cups luci-app-cupsd \
        luci-app-autoreboot luci-app-vlmcsd vlmcsd
    # ppenss 的 main 树没有 autocore (immwrt 树自带), 从 small8 装;
    # 其他型号不装, 避免 feed 版覆盖树内版
    if [[ "${BUILD_DEVICE:-}" == "jdcloud_ipq60xx_ppenss" ]]; then
        ./scripts/feeds install -p small8 -f autocore
    fi
}

install_passwall() {
    echo "正在从官方仓库安装 luci-app-passwall..."
    ./scripts/feeds install -p passwall -f luci-app-passwall
}

install_nikki() {
    echo "正在从官方仓库安装 nikki..."
    ./scripts/feeds install -p nikki -f nikki luci-app-nikki
}

install_fullconenat() {
    if [ ! -d $BUILD_DIR/package/network/utils/fullconenat-nft ]; then
        ./scripts/feeds install -p small8 -f fullconenat-nft
    fi
    if [ ! -d $BUILD_DIR/package/network/utils/fullconenat ]; then
        ./scripts/feeds install -p small8 -f fullconenat
    fi
}

check_default_settings() {
    local settings_dir="$BUILD_DIR/package/emortal/default-settings"
    if [ -z "$(find "$BUILD_DIR/package" -type d -name "default-settings" -print -quit 2>/dev/null)" ]; then
        echo "在 $BUILD_DIR/package 中未找到 default-settings 目录，正在从 immortalwrt 仓库克隆..."
        local tmp_dir
        tmp_dir=$(mktemp -d)
        if git clone --depth 1 --filter=blob:none --sparse https://github.com/immortalwrt/immortalwrt.git "$tmp_dir"; then
            pushd "$tmp_dir" >/dev/null
            git sparse-checkout set package/emortal/default-settings
            mkdir -p "$(dirname "$settings_dir")"
            mv package/emortal/default-settings "$settings_dir"
            popd >/dev/null
            rm -rf "$tmp_dir"
            echo "default-settings 克隆并移动成功。"
        else
            echo "错误：克隆 immortalwrt 仓库失败" >&2
            rm -rf "$tmp_dir"
            exit 1
        fi
    fi
}

add_ax6600_led() {
    local athena_led_dir="$BUILD_DIR/package/emortal/luci-app-athena-led"
    local repo_url="https://github.com/NONGFAH/luci-app-athena-led.git"
    local upstream_led_dir="$BUILD_DIR/package/viking/luci-app-athena-led"

    # 上游 2026-12-28 起把本地包从 package/emortal 搬到 package/viking 并自带 athena-led, 再克隆会出现同名重复包
    if [ -d "$upstream_led_dir" ]; then
        echo "上游已自带 luci-app-athena-led, 跳过克隆"
        rm -rf "$athena_led_dir" 2>/dev/null
        [ -f "$upstream_led_dir/root/usr/sbin/athena-led" ] && chmod +x "$upstream_led_dir/root/usr/sbin/athena-led"
        [ -f "$upstream_led_dir/root/etc/init.d/athena_led" ] && chmod +x "$upstream_led_dir/root/etc/init.d/athena_led"
        return 0
    fi

    echo "正在添加 luci-app-athena-led..."
    rm -rf "$athena_led_dir" 2>/dev/null

    if ! git clone --depth=1 "$repo_url" "$athena_led_dir"; then
        echo "错误：从 $repo_url 克隆 luci-app-athena-led 仓库失败" >&2
        exit 1
    fi

    if [ -d "$athena_led_dir" ]; then
        chmod +x "$athena_led_dir/root/usr/sbin/athena-led"
        chmod +x "$athena_led_dir/root/etc/init.d/athena_led"
    else
        echo "错误：克隆操作后未找到目录 $athena_led_dir" >&2
        exit 1
    fi
}

update_homeproxy() {
    local repo_url="https://github.com/immortalwrt/homeproxy.git"
    local target_dir="$BUILD_DIR/feeds/small8/luci-app-homeproxy"

    if [ -d "$target_dir" ]; then
        echo "正在更新 homeproxy..."
        rm -rf "$target_dir"
        if ! git clone --depth 1 "$repo_url" "$target_dir"; then
            echo "错误：从 $repo_url 克隆 homeproxy 仓库失败" >&2
            exit 1
        fi
    fi
}

add_timecontrol() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-app-timecontrol update."
        return 0
    fi

    local timecontrol_dir="$BUILD_DIR/package/luci-app-timecontrol"
    local repo_url="https://github.com/sirpdboy/luci-app-timecontrol.git"
    rm -rf "$timecontrol_dir" 2>/dev/null
    echo "正在添加 luci-app-timecontrol..."
    if ! git clone --depth 1 "$repo_url" "$timecontrol_dir"; then
        echo "错误：从 $repo_url 克隆 luci-app-timecontrol 仓库失败" >&2
        exit 1
    fi
}

update_adguardhome() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-app-adguardhome update."
        return 0
    fi

    local adguardhome_dir="$BUILD_DIR/package/feeds/small8/luci-app-adguardhome"
    local repo_url="https://github.com/ZqinKing/luci-app-adguardhome.git"

    echo "正在更新 luci-app-adguardhome..."
    rm -rf "$adguardhome_dir" 2>/dev/null

    if ! git clone --depth 1 "$repo_url" "$adguardhome_dir"; then
        echo "错误：从 $repo_url 克隆 luci-app-adguardhome 仓库失败" >&2
        exit 1
    fi
}

update_lucky() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-app-lucky update."
        return 0
    fi

    local lucky_repo_url="https://github.com/gdy666/luci-app-lucky.git"
    local target_small8_dir="$BUILD_DIR/feeds/small8"
    local lucky_dir="$target_small8_dir/lucky"
    local luci_app_lucky_dir="$target_small8_dir/luci-app-lucky"

    if [ ! -d "$lucky_dir" ] || [ ! -d "$luci_app_lucky_dir" ]; then
        echo "Warning: $lucky_dir 或 $luci_app_lucky_dir 不存在，跳过 lucky 源代码更新。" >&2
    else
        local tmp_dir
        tmp_dir=$(mktemp -d)

        echo "正在从 $lucky_repo_url 稀疏检出 luci-app-lucky 和 lucky..."

        if ! git clone --depth 1 --filter=blob:none --no-checkout "$lucky_repo_url" "$tmp_dir"; then
            echo "错误：从 $lucky_repo_url 克隆仓库失败" >&2
            rm -rf "$tmp_dir"
            return 0
        fi

        pushd "$tmp_dir" >/dev/null
        git sparse-checkout init --cone
        git sparse-checkout set luci-app-lucky lucky || {
            echo "错误：稀疏检出 luci-app-lucky 或 lucky 失败" >&2
            popd >/dev/null
            rm -rf "$tmp_dir"
            return 0
        }
        git checkout --quiet

        \cp -rf "$tmp_dir/luci-app-lucky/." "$luci_app_lucky_dir/"
        \cp -rf "$tmp_dir/lucky/." "$lucky_dir/"

        popd >/dev/null
        rm -rf "$tmp_dir"
        echo "luci-app-lucky 和 lucky 源代码更新完成。"
    fi

    local lucky_conf="$BUILD_DIR/feeds/small8/lucky/files/luckyuci"
    if [ -f "$lucky_conf" ]; then
        sed -i "s/option enabled '1'/option enabled '0'/g" "$lucky_conf"
        sed -i "s/option logger '1'/option logger '0'/g" "$lucky_conf"
    fi

    local version
    version=$(find "$BASE_PATH/patches" -name "lucky_*.tar.gz" -printf "%f\n" | head -n 1 | sed -n 's/^lucky_\(.*\)_Linux.*$/\1/p')
    if [ -z "$version" ]; then
        echo "Warning: 未找到 lucky 补丁文件，跳过更新。" >&2
        return 0
    fi

    local makefile_path="$BUILD_DIR/feeds/small8/lucky/Makefile"
    if [ ! -f "$makefile_path" ]; then
        echo "Warning: lucky Makefile not found. Skipping." >&2
        return 0
    fi

    echo "正在更新 lucky Makefile..."
    local arch_fix="LUCKY_ARCH_FIXED=\$(LUCKY_ARCH); [ \"\$(LUCKY_ARCH)\" = \"aarch64\" ] \&\& LUCKY_ARCH_FIXED=\"arm64\";"
    local patch_line="\\t$arch_fix [ -f \$(TOPDIR)/../wrt_core/patches/lucky_${version}_Linux_\${LUCKY_ARCH_FIXED}_wanji.tar.gz ] && install -Dm644 \$(TOPDIR)/../wrt_core/patches/lucky_${version}_Linux_\${LUCKY_ARCH_FIXED}_wanji.tar.gz \$(PKG_BUILD_DIR)/\$(PKG_NAME)_\$(PKG_VERSION)_Linux_\$(LUCKY_ARCH).tar.gz"

    if grep -q "Build/Prepare" "$makefile_path"; then
        sed -i "/Build\\/Prepare/a\\$patch_line" "$makefile_path"
        sed -i '/wget/d' "$makefile_path"
        echo "lucky Makefile 更新完成。"
    else
        echo "Warning: lucky Makefile 中未找到 'Build/Prepare'。跳过。" >&2
    fi
}

update_smartdns() {
    # JDCloud/P2W 在 proxy_lite.config 显式关闭 PassWall 的 SmartDNS 依赖。
    # Gehua 使用独立 compact profile，mipsel 也不会命中 PassWall 的 ARM 默认开启条件。
    # 三者均只使用 MosDNS，无需执行两次不会进入镜像的 SmartDNS 源码克隆。
    if is_build_device "gehua_ghl-r-001_immwrt" || \
        is_build_device "jdcloud_ipq60xx_immwrt" || \
        is_build_device "jdcloud_ipq60xx_ppenss" || \
        is_build_device "p2w_r619ac-128m_immwrt"; then
        log_info "$BUILD_DEVICE: MosDNS-only profile, skip smartdns update."
        return 0
    fi

    local SMARTDNS_REPO="https://github.com/ZqinKing/openwrt-smartdns.git"
    local SMARTDNS_DIR="$BUILD_DIR/feeds/packages/net/smartdns"
    local LUCI_APP_SMARTDNS_REPO="https://github.com/pymumu/luci-app-smartdns.git"
    local LUCI_APP_SMARTDNS_DIR="$BUILD_DIR/feeds/luci/applications/luci-app-smartdns"

    echo "正在更新 smartdns..."
    rm -rf "$SMARTDNS_DIR"
    if ! git clone --depth=1 "$SMARTDNS_REPO" "$SMARTDNS_DIR"; then
        echo "错误：从 $SMARTDNS_REPO 克隆 smartdns 仓库失败" >&2
        exit 1
    fi

    install -Dm644 "$BASE_PATH/patches/100-smartdns-optimize.patch" "$SMARTDNS_DIR/patches/100-smartdns-optimize.patch"
    sed -i '/define Build\/Compile\/smartdns-ui/,/endef/s/CC=\$(TARGET_CC)/CC="\$(TARGET_CC_NOCACHE)"/' "$SMARTDNS_DIR/Makefile"

    # ZqinKing 版 Makefile 按 OpenWrt packages feed 布局 include
    # feeds/packages/lang/rust/rust-package.mk, 但 ImmortalWrt packages feed
    # 没有 lang/rust (rust 基础设施在主树 include/ 下, feed 原版 smartdns
    # 也是 include $(INCLUDE_DIR)/rust-package.mk)。不改则 smartdns 一被
    # 选中就因缺文件编译失败 (sbe1v1k 首编 run 52737791972; jdcloud 靠
    # proxy_lite 关掉 smartdns 未暴露)。smartdns-ui 默认不选, 实际不编 rust。
    sed -i 's|include $(TOPDIR)/feeds/packages/lang/rust/rust-package.mk|include $(INCLUDE_DIR)/rust-package.mk|' "$SMARTDNS_DIR/Makefile"

    # 强制跳过 hash 检查，解决 make download 失败的问题
    sed -i 's/PKG_MIRROR_HASH:=.*/PKG_MIRROR_HASH:=skip/g' "$SMARTDNS_DIR/Makefile"
    sed -i 's/MIRROR_HASH:=.*/MIRROR_HASH:=skip/g' "$SMARTDNS_DIR/Makefile"
    sed -i 's/PKG_HASH:=.*/PKG_HASH:=skip/g' "$SMARTDNS_DIR/Makefile"
    sed -i 's/HASH:=.*/HASH:=skip/g' "$SMARTDNS_DIR/Makefile"

    echo "正在更新 luci-app-smartdns..."
    rm -rf "$LUCI_APP_SMARTDNS_DIR"
    if ! git clone --depth=1 "$LUCI_APP_SMARTDNS_REPO" "$LUCI_APP_SMARTDNS_DIR"; then
        echo "错误：从 $LUCI_APP_SMARTDNS_REPO 克隆 luci-app-smartdns 仓库失败" >&2
        exit 1
    fi
}

update_openclash() {
    # OpenClash 仅保留给 x64 家族 (x64 / dell_wyse_3040)，其余设备跳过源码同步
    if ! is_build_device "x64_immwrt" && ! is_build_device "dell_wyse_3040_immwrt"; then
        log_info "非 x64 家族设备：跳过 OpenClash 源码同步。"
        return 0
    fi

    local repo_url="https://github.com/vernesong/OpenClash.git"
    local openclash_dir="$BUILD_DIR/package/luci-app-openclash"
    local conflicting_paths=(
        "$BUILD_DIR/feeds/small8/luci-app-openclash"
        "$BUILD_DIR/feeds/luci/applications/luci-app-openclash"
        "$BUILD_DIR/package/feeds/small8/luci-app-openclash"
        "$BUILD_DIR/package/feeds/luci/luci-app-openclash"
        "$openclash_dir"
    )

    log_info "正在更新/同步官方 OpenClash 源码 (vernesong/OpenClash)..."

    local path
    for path in "${conflicting_paths[@]}"; do
        if [ -e "$path" ] || [ -L "$path" ]; then
            rm -rf "$path" 2>/dev/null
        fi
    done

    local tmp_dir
    tmp_dir=$(mktemp -d) || return 1

    if ! git_no_maintenance clone --depth 1 --filter=blob:none --no-checkout "$repo_url" "$tmp_dir"; then
        echo "错误：从 $repo_url 克隆 OpenClash 仓库失败" >&2
        cleanup_tmp_dir "$tmp_dir"
        exit 1
    fi

    git_no_maintenance -C "$tmp_dir" sparse-checkout init --cone || { cleanup_tmp_dir "$tmp_dir"; return 1; }
    git_no_maintenance -C "$tmp_dir" sparse-checkout set luci-app-openclash || { cleanup_tmp_dir "$tmp_dir"; return 1; }
    git_no_maintenance -C "$tmp_dir" checkout --quiet || { cleanup_tmp_dir "$tmp_dir"; return 1; }

    mkdir -p "$(dirname "$openclash_dir")"
    mv "$tmp_dir/luci-app-openclash" "$openclash_dir" || { cleanup_tmp_dir "$tmp_dir"; return 1; }
    cleanup_tmp_dir "$tmp_dir"

    local makefile_path="$openclash_dir/Makefile"
    if [ -f "$makefile_path" ]; then
        sed -i 's/PKG_RELEASE:=beta/PKG_RELEASE:=1/g' "$makefile_path" 2>/dev/null || true
    fi

    if [ -d "$openclash_dir/root/etc/init.d" ]; then
        chmod +x "$openclash_dir/root/etc/init.d/"* 2>/dev/null || true
    fi

    log_success "OpenClash 官方源码同步完成"
}

update_diskman() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip diskman update."
        return 0
    fi

    local path="$BUILD_DIR/feeds/luci/applications/luci-app-diskman"
    local repo_url="https://github.com/lisaac/luci-app-diskman.git"
    local tmp_dir

    if [ -d "$path" ]; then
        echo "正在更新 diskman..."
        \rm -rf "$path"

        tmp_dir=$(mktemp -d) || return 1
        if ! git_no_maintenance clone --filter=blob:none --no-checkout "$repo_url" "$tmp_dir"; then
            echo "错误：从 $repo_url 克隆 diskman 仓库失败" >&2
            cleanup_tmp_dir "$tmp_dir"
            exit 1
        fi

        git_no_maintenance -C "$tmp_dir" sparse-checkout init --cone || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" sparse-checkout set applications/luci-app-diskman || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" checkout --quiet || { cleanup_tmp_dir "$tmp_dir"; return 1; }

        mv "$tmp_dir/applications/luci-app-diskman" "$path" || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        cleanup_tmp_dir "$tmp_dir"

        sed -i 's/fs-ntfs /fs-ntfs3 /g' "$path/Makefile"
        sed -i '/ntfs-3g-utils /d' "$path/Makefile"
    fi
}

_sync_luci_lib_docker() {
    local lib_path="$BUILD_DIR/feeds/luci/libs/luci-lib-docker"
    local repo_url="https://github.com/lisaac/luci-lib-docker.git"
    local tmp_dir
    
    if [ ! -d "$lib_path" ]; then
        echo "正在同步 luci-lib-docker..."
        mkdir -p "$BUILD_DIR/feeds/luci/libs" || return

        tmp_dir=$(mktemp -d) || return 1
        if ! git_no_maintenance clone --filter=blob:none --no-checkout "$repo_url" "$tmp_dir"; then
            echo "错误：从 $repo_url 克隆 luci-lib-docker 仓库失败" >&2
            cleanup_tmp_dir "$tmp_dir"
            exit 1
        fi

        git_no_maintenance -C "$tmp_dir" sparse-checkout init --cone || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" sparse-checkout set collections/luci-lib-docker || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" checkout --quiet || { cleanup_tmp_dir "$tmp_dir"; return 1; }

        mv "$tmp_dir/collections/luci-lib-docker" "$lib_path" || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        cleanup_tmp_dir "$tmp_dir"
        echo "luci-lib-docker 同步完成"
    fi
}

update_dockerman() {
    local path="$BUILD_DIR/feeds/luci/applications/luci-app-dockerman"
    local repo_url="https://github.com/lisaac/luci-app-dockerman.git"
    local tmp_dir

    if [ -d "$path" ]; then
        echo "正在更新 dockerman..."
        _sync_luci_lib_docker || return
        
        \rm -rf "$path"

        tmp_dir=$(mktemp -d) || return 1
        if ! git_no_maintenance clone --filter=blob:none --no-checkout "$repo_url" "$tmp_dir"; then
            echo "错误：从 $repo_url 克隆 dockerman 仓库失败" >&2
            cleanup_tmp_dir "$tmp_dir"
            exit 1
        fi

        git_no_maintenance -C "$tmp_dir" sparse-checkout init --cone || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" sparse-checkout set applications/luci-app-dockerman || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        git_no_maintenance -C "$tmp_dir" checkout --quiet || { cleanup_tmp_dir "$tmp_dir"; return 1; }

        mv "$tmp_dir/applications/luci-app-dockerman" "$path" || { cleanup_tmp_dir "$tmp_dir"; return 1; }
        cleanup_tmp_dir "$tmp_dir"

        if declare -F docker_stack_sync_dockerman_nftables_compat >/dev/null 2>&1; then
            docker_stack_sync_dockerman_nftables_compat "$BUILD_DIR" "0" || return 1
        fi

        echo "dockerman 更新完成"
    fi
}

add_quickfile() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-app-quickfile update."
        return 0
    fi

    local repo_url="https://github.com/sbwml/luci-app-quickfile.git"
    local target_dir="$BUILD_DIR/package/emortal/quickfile"
    if [ -d "$target_dir" ]; then
        rm -rf "$target_dir"
    fi
    echo "正在添加 luci-app-quickfile..."
    if ! git clone --depth 1 "$repo_url" "$target_dir"; then
        echo "错误：从 $repo_url 克隆 luci-app-quickfile 仓库失败" >&2
        exit 1
    fi

    local makefile_path="$target_dir/quickfile/Makefile"
    if [ -f "$makefile_path" ]; then
        sed -i '/\t\$(INSTALL_BIN) \$(PKG_BUILD_DIR)\/quickfile-\$(ARCH_PACKAGES)/c\
\tif [ "\$(ARCH_PACKAGES)" = "x86_64" ]; then \\\
\t\t\$(INSTALL_BIN) \$(PKG_BUILD_DIR)\/quickfile-x86_64 \$(1)\/usr\/bin\/quickfile; \\\
\telse \\\
\t\t\$(INSTALL_BIN) \$(PKG_BUILD_DIR)\/quickfile-aarch64_generic \$(1)\/usr\/bin\/quickfile; \\\
\tfi' "$makefile_path"
    fi
}

update_argon() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-theme-argon update."
        return 0
    fi

    local repo_url="https://github.com/ZqinKing/luci-theme-argon.git"
    local dst_theme_path="$BUILD_DIR/feeds/luci/themes/luci-theme-argon"
    local tmp_dir
    tmp_dir=$(mktemp -d)

    echo "正在更新 argon 主题..."

    if ! git clone --depth 1 "$repo_url" "$tmp_dir"; then
        echo "错误：从 $repo_url 克隆 argon 主题仓库失败" >&2
        rm -rf "$tmp_dir"
        exit 1
    fi

    rm -rf "$dst_theme_path"
    rm -rf "$tmp_dir/.git"
    mv "$tmp_dir" "$dst_theme_path"

    # 确保 luci-theme-argon Makefile 中包含 +ucode-mod-math 依赖
    for mk in "$dst_theme_path/Makefile" "$BUILD_DIR/package/feeds/luci/luci-theme-argon/Makefile"; do
        if [ -f "$mk" ]; then
            if ! grep -q 'ucode-mod-math' "$mk"; then
                sed -i 's/DEPENDS:=/DEPENDS:=+ucode-mod-math /g' "$mk"
            fi
        fi
    done

    echo "luci-theme-argon 更新完成 (已补齐 ucode-mod-math 依赖)"
}

update_design() {
    if is_build_device "gehua_ghl-r-001_immwrt"; then
        log_info "Gehua 32M profile: skip luci-theme-design update."
        return 0
    fi

    local repo_url="https://github.com/0x676e67/luci-theme-design.git"
    local dst_theme_path="$BUILD_DIR/feeds/luci/themes/luci-theme-design"
    local tmp_dir
    tmp_dir=$(mktemp -d)

    echo "正在更新 design 主题 (JS 版本)..."

    if ! git clone --depth 1 -b js "$repo_url" "$tmp_dir"; then
        echo "错误：从 $repo_url 克隆 design 主题仓库失败" >&2
        rm -rf "$tmp_dir"
        exit 1
    fi

    rm -rf "$dst_theme_path"
    rm -rf "$tmp_dir/.git"
    mv "$tmp_dir" "$dst_theme_path"

    echo "luci-theme-design 更新完成"
}

remove_attendedsysupgrade() {
    find "$BUILD_DIR/feeds/luci/collections" -name "Makefile" | while read -r makefile; do
        if grep -q "luci-app-attendedsysupgrade" "$makefile"; then
            sed -i "/luci-app-attendedsysupgrade/d" "$makefile"
            echo "Removed luci-app-attendedsysupgrade from $makefile"
        fi
    done
}

update_package() {
    local dir=$(find "$BUILD_DIR/package" \( -type d -o -type l \) -name "$1")
    if [ -z "$dir" ]; then
        return 0
    fi
    local branch="$2"
    if [ -z "$branch" ]; then
        branch="releases"
    fi
    local mk_path="$dir/Makefile"
    if [ -f "$mk_path" ]; then
        local PKG_REPO=$(grep -oE "^PKG_GIT_URL.*github.com(/[-_a-zA-Z0-9]{1,}){2}" "$mk_path" | awk -F"/" '{print $(NF - 1) "/" $NF}')
        if [ -z "$PKG_REPO" ]; then
            PKG_REPO=$(grep -oE "^PKG_SOURCE_URL.*github.com(/[-_a-zA-Z0-9]{1,}){2}" "$mk_path" | awk -F"/" '{print $(NF - 1) "/" $NF}')
            if [ -z "$PKG_REPO" ]; then
                echo "错误：无法从 $mk_path 提取 PKG_REPO" >&2
                return 1
            fi
        fi
        local PKG_VER
        if ! PKG_VER=$(curl -fsSL "https://api.github.com/repos/$PKG_REPO/$branch" | jq -r '.[0] | .tag_name // .name'); then
            echo "错误：从 https://api.github.com/repos/$PKG_REPO/$branch 获取版本信息失败" >&2
            return 1
        fi
        if [ -n "$3" ]; then
            PKG_VER="$3"
        fi
        local PKG_VER_CLEAN
        PKG_VER_CLEAN=$(echo "$PKG_VER" | sed 's/^v//')
        if grep -q "^PKG_GIT_SHORT_COMMIT:=" "$mk_path"; then
            local PKG_GIT_URL_RAW
            PKG_GIT_URL_RAW=$(awk -F"=" '/^PKG_GIT_URL:=/ {print $NF}' "$mk_path")
            local PKG_GIT_REF_RAW
            PKG_GIT_REF_RAW=$(awk -F"=" '/^PKG_GIT_REF:=/ {print $NF}' "$mk_path")

            if [ -z "$PKG_GIT_URL_RAW" ] || [ -z "$PKG_GIT_REF_RAW" ]; then
                echo "错误：$mk_path 缺少 PKG_GIT_URL 或 PKG_GIT_REF，无法更新 PKG_GIT_SHORT_COMMIT" >&2
                return 1
            fi

            local PKG_GIT_REF_RESOLVED
            PKG_GIT_REF_RESOLVED=$(echo "$PKG_GIT_REF_RAW" | sed "s/\$(PKG_VERSION)/$PKG_VER_CLEAN/g; s/\${PKG_VERSION}/$PKG_VER_CLEAN/g")

            local PKG_GIT_REF_TAG="${PKG_GIT_REF_RESOLVED#refs/tags/}"

            local COMMIT_SHA
            local LS_REMOTE_OUTPUT
            LS_REMOTE_OUTPUT=$(git ls-remote "https://$PKG_GIT_URL_RAW" "refs/tags/${PKG_GIT_REF_TAG}" "refs/tags/${PKG_GIT_REF_TAG}^{}" 2>/dev/null)
            COMMIT_SHA=$(echo "$LS_REMOTE_OUTPUT" | awk '/\^\{\}$/ {print $1; exit}')
            if [ -z "$COMMIT_SHA" ]; then
                COMMIT_SHA=$(echo "$LS_REMOTE_OUTPUT" | awk 'NR==1{print $1}')
            fi
            if [ -z "$COMMIT_SHA" ]; then
                COMMIT_SHA=$(git ls-remote "https://$PKG_GIT_URL_RAW" "${PKG_GIT_REF_RESOLVED}^{}" 2>/dev/null | awk 'NR==1{print $1}')
            fi
            if [ -z "$COMMIT_SHA" ]; then
                COMMIT_SHA=$(git ls-remote "https://$PKG_GIT_URL_RAW" "$PKG_GIT_REF_RESOLVED" 2>/dev/null | awk 'NR==1{print $1}')
            fi
            if [ -z "$COMMIT_SHA" ]; then
                echo "错误：无法从 https://$PKG_GIT_URL_RAW 获取 $PKG_GIT_REF_RESOLVED 的提交哈希" >&2
                return 1
            fi

            local SHORT_COMMIT
            SHORT_COMMIT=$(echo "$COMMIT_SHA" | cut -c1-7)
            sed -i "s/^PKG_GIT_SHORT_COMMIT:=.*/PKG_GIT_SHORT_COMMIT:=$SHORT_COMMIT/g" "$mk_path"
        fi
        PKG_VER=$(echo "$PKG_VER" | grep -oE "[\.0-9]{1,}")

        local PKG_NAME=$(awk -F"=" '/PKG_NAME:=/ {print $NF}' "$mk_path" | grep -oE "[-_:/\$\(\)\?\.a-zA-Z0-9]{1,}")
        local PKG_SOURCE=$(awk -F"=" '/PKG_SOURCE:=/ {print $NF}' "$mk_path" | grep -oE "[-_:/\$\(\)\?\.a-zA-Z0-9]{1,}")
        local PKG_SOURCE_URL=$(awk -F"=" '/PKG_SOURCE_URL:=/ {print $NF}' "$mk_path" | grep -oE "[-_:/\$\(\)\{\}\?\.a-zA-Z0-9]{1,}")
        local PKG_GIT_URL=$(awk -F"=" '/PKG_GIT_URL:=/ {print $NF}' "$mk_path")
        local PKG_GIT_REF=$(awk -F"=" '/PKG_GIT_REF:=/ {print $NF}' "$mk_path")

        PKG_SOURCE_URL=${PKG_SOURCE_URL//\$\(PKG_GIT_URL\)/$PKG_GIT_URL}
        PKG_SOURCE_URL=${PKG_SOURCE_URL//\$\(PKG_GIT_REF\)/$PKG_GIT_REF}
        PKG_SOURCE_URL=${PKG_SOURCE_URL//\$\(PKG_NAME\)/$PKG_NAME}
        PKG_SOURCE_URL=$(echo "$PKG_SOURCE_URL" | sed "s/\${PKG_VERSION}/$PKG_VER/g; s/\$(PKG_VERSION)/$PKG_VER/g")
        PKG_SOURCE=${PKG_SOURCE//\$\(PKG_NAME\)/$PKG_NAME}
        PKG_SOURCE=${PKG_SOURCE//\$\(PKG_VERSION\)/$PKG_VER}

        local PKG_HASH
        if ! PKG_HASH=$(curl -fsSL "$PKG_SOURCE_URL""$PKG_SOURCE" | sha256sum | cut -b -64); then
            echo "错误：从 $PKG_SOURCE_URL$PKG_SOURCE 获取软件包哈希失败" >&2
            return 1
        fi

        sed -i 's/^PKG_VERSION:=.*/PKG_VERSION:='$PKG_VER'/g' "$mk_path"
        sed -i 's/^PKG_HASH:=.*/PKG_HASH:='$PKG_HASH'/g' "$mk_path"

        echo "更新软件包 $1 到 $PKG_VER $PKG_HASH"
    fi
}

# oaf 内核模块多处未 include <linux/string.h>, 旧内核靠传递包含拿到
# strncpy 等声明; Linux 7.3 头文件不再传递包含, implicit-function-declaration
# 直接报错。首编只补 fwx.h 不够: fwx_main.c 等不经 fwx.h 拿到声明
# (run 52760613157 fwx_main.c:295 strncpy 报错)。审计 small8 oaf 全部
# .c/.h: 用 string 函数的文件有 k_json/fwx_utils/fwx_main/fwx_mac/
# fwx_config/fwx_client_fs/fwx_client, 仅 fwx_utils.c/fwx_client.c 自带
# include。统一给 src 下每个 .c 顶部补 include (幂等), 一次覆盖全部
# 编译单元, 不再逐文件挤。仅 ppenss 调用, 不影响 immwrt 型号的 feed 内容。
fix_oaf_string_h() {
    local oaf_src="$BUILD_DIR/feeds/small8/oaf/src"
    [ -d "$oaf_src" ] || return 0
    local f
    for f in "$oaf_src"/*.c; do
        [ -f "$f" ] || continue
        if ! grep -q 'linux/string.h' "$f"; then
            echo "正在修复 oaf $(basename "$f") 缺 <linux/string.h> (Linux 7.3)..."
            sed -i '1i #include <linux/string.h>' "$f"
        fi
    done
}

# Linux 7.2 起 strncpy 从内核 API 彻底移除 (7.3.11 无声明, run 52867993287
# fwx_main.c:296 implicit declaration), 补 string.h 也没用。审计 small8 oaf
# 全部 30 处 strncpy, 按语义逐处替换 (无一处依赖 strncpy 的补零填充:
# 目标要么 kzalloc/清零、要么事后显式写 NUL):
# - 源为 NUL 结尾字符串 -> strscpy (app_name/host/visiting_url, 共 7 处);
# - 源为非 NUL 结尾的定长片段 (解析 ';'/'|' 分隔字段, 长度 p-begin) ->
#   memcpy + min_t 限界到 sizeof(dst)-1 并补 NUL (原 strncpy 对目标大小
#   无界, 片段超长会溢出, 一并修掉; 共 15 处);
# - 长度已预先限界且事后显式 NUL -> memcpy 原样 (host_buf/reg_url_buf/
#   feature/dump_str, 共 7 处);
# - k_trim 原地左移与源重叠 -> memmove (1 处); visiting_url 计入 strscpy。
# 另扫已移除 API: strlcpy 内核 6.8 已移除, oaf 无调用; strcpy/sprintf
# 仍在 7.3 声明中 (仅 deprecated), 不动。幂等: 模式只匹配 strncpy 原文,
# 重跑无操作; 替换后仍残留 strncpy 说明上游新增调用点, 直接报错停构建,
# 避免编到一半才 implicit declaration。仅 ppenss 调用。
fix_oaf_strncpy() {
    local oaf_src="$BUILD_DIR/feeds/small8/oaf/src"
    [ -d "$oaf_src" ] || return 0
    grep -rq 'strncpy' "$oaf_src" || return 0
    echo "正在修复 oaf strncpy 已被 Linux 7.2+ 移除的问题..."
    local main_c="$oaf_src/fwx_main.c"
    if ! grep -q 'linux/minmax.h' "$main_c"; then
        sed -i '1i #include <linux/minmax.h>' "$main_c"
    fi
    # fwx_utils.c: k_trim 重叠拷贝用 memmove; dump_str 定长数据用 memcpy
    sed -i 's|strncpy(s, start, len);|memmove(s, start, len);|' "$oaf_src/fwx_utils.c"
    sed -i 's|strncpy(buf, p, len);|memcpy(buf, p, len);|' "$oaf_src/fwx_utils.c"
    # fwx_client_fs.c: 源为定长字段, strscpy 限读且保证 NUL 结尾
    sed -i 's|strncpy(visiting_url, node->visiting.visiting_url, sizeof(visiting_url));|strscpy(visiting_url, node->visiting.visiting_url, sizeof(visiting_url));|' "$oaf_src/fwx_client_fs.c"
    # fwx_main.c: 长度已限界 + 事后显式 NUL, memcpy 原样
    sed -i 's|strncpy(host_buf, flow->https.url_pos, copy_len);|memcpy(host_buf, flow->https.url_pos, copy_len);|' "$main_c"
    sed -i 's|strncpy(host_buf, flow->http.host_pos, copy_len);|memcpy(host_buf, flow->http.host_pos, copy_len);|' "$main_c"
    sed -i 's|strncpy(host_buf, flow->dns.domain\[index\], copy_len);|memcpy(host_buf, flow->dns.domain[index], copy_len);|' "$main_c"
    sed -i 's|strncpy(reg_url_buf, flow->http.url_pos, MAX_URL_MATCH_LEN - 1);|memcpy(reg_url_buf, flow->http.url_pos, MAX_URL_MATCH_LEN - 1);|' "$main_c"
    sed -i 's|strncpy(reg_url_buf, flow->http.url_pos, flow->http.url_len);|memcpy(reg_url_buf, flow->http.url_pos, flow->http.url_len);|' "$main_c"
    sed -i 's|strncpy(feature, data, len);|memcpy(feature, data, len);|' "$main_c"
    # fwx_main.c: 源为 NUL 结尾字符串, strscpy
    sed -i 's|strncpy(node->app_name, name, sizeof(node->app_name) - 1);|strscpy(node->app_name, name, sizeof(node->app_name));|' "$main_c"
    sed -i 's|strncpy(app_name, name_text, app_name_len - 1);|strscpy(app_name, name_text, app_name_len);|' "$main_c"
    sed -i 's|strncpy(flow->app_name, node->app_name, sizeof(flow->app_name) - 1);|strscpy(flow->app_name, node->app_name, sizeof(flow->app_name));|g' "$main_c"
    sed -i 's|strncpy(new_node->host, host_buf, 63);|strscpy(new_node->host, host_buf, sizeof(new_node->host));|' "$main_c"
    # fwx_main.c: 非 NUL 结尾片段拷贝, memcpy 限界 + 补 NUL
    # 审计 (run 52891871652): 15 处多语句替换中, pos 一处在无大括号
    # if/else 单语句位置 (补 NUL 脱离分支致 else 悬空), feature_buf 一处
    # 在无大括号 if 下 (补 NUL 变无条件执行); 其余 13 处在 {} 块内、
    # switch case 或顺序语句中本无问题。为防上游挪动代码再踩, 多语句
    # 替换统一写成逗号表达式单语句 (memcpy(...), dst[...] = '\0');,
    # 任意单语句位置都安全; pos 的 if/else 处另加大括号双保险 (三 tab
    # 缩进的那处先于通用替换处理, 四 tab 的块内处走通用替换)。
    sed -i "s|^\t\t\tstrncpy(pos, begin, p - begin);|\t\t\t{\n\t\t\t\tmemcpy(pos, begin, min_t(size_t, p - begin, sizeof(pos) - 1));\n\t\t\t\tpos[sizeof(pos) - 1] = '\\\\0';\n\t\t\t}|" "$main_c"
    local dst
    for dst in pos one_port_buf proto_str src_port_str dst_port_str \
               host_url request_url dict search_str tmp_buf; do
        sed -i "s|strncpy($dst, begin, p - begin);|(memcpy($dst, begin, min_t(size_t, p - begin, sizeof($dst) - 1)), $dst[sizeof($dst) - 1] = '\\\\0');|g" "$main_c"
    done
    sed -i "s|strncpy(feature_buf, pos, len);|(memcpy(feature_buf, pos, min_t(size_t, len, MAX_FEATURE_LINE_LEN - 1)), feature_buf[MAX_FEATURE_LINE_LEN - 1] = '\\\\0');|" "$main_c"
    if grep -rq 'strncpy' "$oaf_src"; then
        echo "错误: oaf 仍有未处理的 strncpy 调用点 (上游新增?), 需人工审计:" >&2
        grep -rn 'strncpy' "$oaf_src" >&2
        return 1
    fi
}

# run 52914859544: fwx_client.c 用 NF_IP_PRI_FIRST/LAST 却只 include 了
# <linux/netfilter_ipv6.h>, 没 include <linux/netfilter_ipv4.h>; 旧内核靠
# 传递包含拿到, 7.3 头文件不再传递, 直接 undeclared。核对 7.3.11 上游
# 头文件: enum nf_ip_hook_priorities 仍在 uapi/linux/netfilter_ipv4.h
# (NF_IP_PRI_FIRST=__KERNEL_INT_MIN, NF_IP_PRI_LAST=__KERNEL_INT_MAX),
# 常量并未移除, 不能用 #ifndef+宏定义兼容 (枚举常量不是宏, #ifndef
# 恒真, 一旦头文件被包含就会与枚举重定义冲突)。正确修法是补 include:
# 给 oaf 全部用到 NF_IP_PRI_* 却缺 netfilter_ipv4.h 的 .c 顶部补上
# (幂等, 覆盖未来上游新增文件)。审计其余 netfilter/内核 API 对照
# 7.3.11 头文件均仍在 (见提交说明), 无需再改。仅 ppenss 调用。
fix_oaf_netfilter_h() {
    local oaf_src="$BUILD_DIR/feeds/small8/oaf/src"
    [ -d "$oaf_src" ] || return 0
    local f
    for f in "$oaf_src"/*.c; do
        [ -f "$f" ] || continue
        if grep -q 'NF_IP_PRI_' "$f" && ! grep -q 'linux/netfilter_ipv4.h' "$f"; then
            echo "正在修复 oaf $(basename "$f") 缺 <linux/netfilter_ipv4.h> (Linux 7.3)..."
            sed -i '1i #include <linux/netfilter_ipv4.h>' "$f"
        fi
    done
}

# vlmcsd (KMS) 首编 run 52741592993 download/compile 均失败的真因:
# OpenWrt main 树 git 源下载打包格式已换成 .tar.zst (zstd), small8
# vlmcsd 的 PKG_MIRROR_HASH 还是旧格式的, hash 对不上直接失败;
# immwrt 树仍是旧格式故正常。按 main 树打包方式 (git archive +
# tar --sort=name --mtime=提交时间 | zstd -T0 --ultra -20) 本地复刻
# 算出新 hash 并用 fullconenat 的已知双 hash 验证复刻方法无误。
# 仅当上游源码版本仍是 e5990804 时替换; 版本变了说明 feed 已更新,
# 不再覆盖, 避免把新 hash 改回旧的。仅 ppenss 调用。
fix_vlmcsd_mirror_hash() {
    local mk="$BUILD_DIR/feeds/small8/vlmcsd/Makefile"
    if [ -f "$mk" ] && grep -q 'PKG_SOURCE_VERSION:=e599080486478e219cd065e141d6de050a450c27' "$mk"; then
        echo "正在修复 vlmcsd PKG_MIRROR_HASH 为 main 树 .tar.zst 格式..."
        sed -i 's|^PKG_MIRROR_HASH:=.*|PKG_MIRROR_HASH:=e7417aa33ebd6a2a9f2c0e5831b1db02d1b9141ef40f3f660c66f3228184d4b3|' "$mk"
    fi
    # small8 里有两份 vlmcsd, feeds 实际装的是 other/lean/vlmcsd
    # (tar.gz 版, 下载 hash 正常), 上面的 git 版 hash 修正只是防去重
    # 结果变化的保险。lean 版 compile 秒失败 (run 52984204585) 真因:
    # 它没像 git 版那样传 CC="$(TARGET_CC_NOCACHE)", OpenWrt 默认
    # MAKE_VARS 的 CC 带 ccache 前缀 (CONFIG_CCACHE=y), vlmcsd 的
    # src/GNUmakefile 把 $(notdir $(CC)) 拼进 -DVLMCSD_COMPILER 定义,
    # 带空格的 CC 使定义被 shell 拆开, gcc 多出一个输入文件直接报错
    # (本地复刻: make CC="ccache gcc" 同样秒失败)。补 NOCACHE CC。
    # 注意 lean 版原行是续行形式:
    #   MAKE_FLAGS += \
    #       -C $(PKG_BUILD_DIR)
    # 替换时必须保留行尾反斜杠, 否则下一行 tab 开头的 -C 变成孤立
    # recipe, Makefile 解析直接报 recipe commences before first
    # target, vlmcsd 包不存在, 到 package/install 才因 luci-app-vlmcsd
    # 依赖缺失失败 (run 53054462852)。
    local lean_mk="$BUILD_DIR/feeds/small8/other/lean/vlmcsd/Makefile"
    if [ -f "$lean_mk" ] && ! grep -q 'TARGET_CC_NOCACHE' "$lean_mk"; then
        echo "正在修复 lean vlmcsd 的 CC (去 ccache 前缀)..."
        sed -i 's|^MAKE_FLAGS +=.*|MAKE_FLAGS += CC="$(TARGET_CC_NOCACHE)" \\|' "$lean_mk"
    fi
}

# FullCone NAT (ppenss): sonic 版 TCP+UDP 全协议 FullCone, 移植自
# VIKINGYFY/immortalwrt owrt 分支 (6.18 版在用)。旧方案 nft-fullcone
# 外置模块只有 UDP 真 FullCone、TCP 降级 masquerade, 已互斥替换
# (同名 nft 表达式不能共存, deconfig 不再选 kmod-nft-fullcone)。
# 组成:
# - 内核补丁 984~986 (wrt_core/patches/fullcone-sonic/kernel/)
#   装入 target/linux/generic/hack-7.3: 984 改 nf_nat_core
#   (nat_by_manip_src 三元组表 EIM+EIF, CONFIG_NF_NAT_FULLCONE
#   开关), 985 xt_MASQUERADE FULLCONE target, 986 nft_masq
#   fullcone 表达式。33 个 hunk 对 Linux 7.3 源码逐段核对全命中
#   (仅行号偏移), hack/pending/backport-7.3 无补丁碰这几个文件。
# - generic config-7.3 补 "# CONFIG_NF_NAT_FULLCONE is not set":
#   hack 205 对未登记新符号 abort 配置; 实际开启靠
#   fullconenat-sonic 包的 KCONFIG。
# - fullconenat-sonic 包 (patches/fullcone-sonic/package/) 装入
#   package/network/utils/: 已去 @LINUX_6_18 门控与
#   CONFIG_NF_CT_PROTO_UDPLITE (7.x 已移除 UDP-Lite), 带
#   uci-defaults 转换脚本 (defaults/zone fullcone 置 1)。
# - firewall4 sonic 补丁 001+002+003: defaults.fullcone 与
#   zone.fullcone 双开关, 入站反查排在显式端口转发/UPnP 之后,
#   input 链只放行显式转发 (ct status dnat 按原目标匹配),
#   默认 WAN 开; 003 加 zone.fullcone_src 段限制 (默认
#   10.10.10.0/24, 空=不限, 入站 EIF 不限源) 与 fullcone
#   规则 nft counter (fullcone-stats 读数, LuCI 显示)。
#   zone-masq 模板已删 udplite (7.3 nft 不认该
#   l4proto 名, 留着规则加载直接失败)。
# - libnftnl/nftables 沿用 patches/fullcone/ 的表达式补丁:
#   属性 ABI 与 sonic 版一致, 且已在 ppenss 树编译验证
#   (含 Makefile.in 同步防 automake 重新生成), sonic 版
#   libnftnl 补丁缺 Makefile.in 同步, 不换。
# PPE 硬件加速不用关: 映射由 CPU conntrack 首包决定, PPE 只
# offload 已定五元组; 陌生入站 PPE 查表 miss 落 CPU 反查。
# 仅 ppenss 调用, 不影响 immwrt 型号 (其树内自带 sonic 版)。
add_fullcone_support() {
    echo "正在添加 FullCone NAT 支持 (sonic 内核补丁 + fw4/libnftnl/nftables 补丁)..."
    local sonic="$BASE_PATH/patches/fullcone-sonic"
    install -Dm644 "$BASE_PATH/patches/fullcone/001-libnftnl-add-fullcone-expression-support.patch" \
        "$BUILD_DIR/package/libs/libnftnl/patches/001-libnftnl-add-fullcone-expression-support.patch"
    install -Dm644 "$BASE_PATH/patches/fullcone/002-nftables-add-fullcone-expression-support.patch" \
        "$BUILD_DIR/package/network/utils/nftables/patches/002-nftables-add-fullcone-expression-support.patch"
    install -Dm644 "$sonic/firewall4/001-sonic-fullcone.patch" \
        "$BUILD_DIR/package/network/config/firewall4/patches/001-sonic-fullcone.patch"
    install -Dm644 "$sonic/firewall4/002-default-enable-fullcone.patch" \
        "$BUILD_DIR/package/network/config/firewall4/patches/002-default-enable-fullcone.patch"
    install -Dm644 "$sonic/firewall4/003-fullcone-src-subnets-counter.patch" \
        "$BUILD_DIR/package/network/config/firewall4/patches/003-fullcone-src-subnets-counter.patch"
    local kp
    for kp in 984-add-sonic-fullcone-support.patch \
              985-add-sonic-fullcone-to-ipt.patch \
              986-add-sonic-fullcone-to-nft.patch; do
        install -Dm644 "$sonic/kernel/$kp" \
            "$BUILD_DIR/target/linux/generic/hack-7.3/$kp"
    done
    local gcfg="$BUILD_DIR/target/linux/generic/config-7.3"
    if [ -f "$gcfg" ] && ! grep -q 'CONFIG_NF_NAT_FULLCONE' "$gcfg"; then
        echo '# CONFIG_NF_NAT_FULLCONE is not set' >> "$gcfg"
    fi
    install -Dm644 "$sonic/package/fullconenat-sonic/Makefile" \
        "$BUILD_DIR/package/network/utils/fullconenat-sonic/Makefile"
    install -Dm755 "$sonic/package/fullconenat-sonic/files/90-fullconenat-sonic" \
        "$BUILD_DIR/package/network/utils/fullconenat-sonic/files/90-fullconenat-sonic"
    install -Dm755 "$sonic/package/fullconenat-sonic/files/fullcone-stats" \
        "$BUILD_DIR/package/network/utils/fullconenat-sonic/files/fullcone-stats"
}

# ppenss 用 stock LuCI feed, 没有 immortalwrt 的状态页 CPU/温度显示
# 与防火墙 FullCone 开关。补丁 (wrt_core/patches/luci-ppenss.patch,
# 相对 feeds/luci 根) 移植 immortalwrt 的三处: luci-base rpcd 增加
# getCPUInfo/getTempInfo/getCPUUsage/getCPUBench 方法与 fullcone
# 特性探测, luci-mod-status 状态页显示 CPU/温度/占用,
# luci-app-firewall 区域页加 FullCone NAT 开关。幂等: 已打过跳过;
# 上游 LuCI 改动致补丁打不上时直接报错停构建 (发生在更新阶段,
# 不会编到一半才发现), 需人工刷新补丁。仅 ppenss 调用。
patch_luci_ppenss() {
    local luci_dir="$BUILD_DIR/feeds/luci"
    [ -d "$luci_dir" ] || return 0
    if grep -q 'getFullconeStats' "$luci_dir/modules/luci-base/root/usr/share/rpcd/ucode/luci" 2>/dev/null; then
        return 0
    fi
    echo "正在给 LuCI 打 ppenss 补丁 (状态页 CPU/温度 + FullCone 开关)..."
    if ! patch -p1 -d "$luci_dir" < "$BASE_PATH/patches/luci-ppenss.patch"; then
        echo "错误: luci-ppenss.patch 应用失败 (上游 LuCI 已改动?), 需人工刷新补丁" >&2
        return 1
    fi
}

fix_trojan_plus() {
    local trojan_dir="$BUILD_DIR/feeds/small8/trojan-plus"
    local makefile_path="$trojan_dir/Makefile"
    if [ -f "$makefile_path" ]; then
        echo "正在修复 trojan-plus Boost 1.86+ 适配问题 (完整补丁 & 依赖移除)..."
        
        # 1. 移除 Makefile 中的 boost-system 依赖 (Boost 1.86+ 已移除相关二进制包)
        sed -i 's/+boost-system//g' "$makefile_path"

        mkdir -p "$trojan_dir/patches"

        # 2. 修复 Boost system 链接补丁
        cat > "$trojan_dir/patches/010-fix-boost-system.patch" << 'EOF'
--- a/CMakeLists.txt
+++ b/CMakeLists.txt
@@ -174,7 +174,7 @@
     target_link_libraries(trojan ${ANDROID_MY_LIBS_LIBRARIES})
 else()
-    find_package(Boost 1.66.0 REQUIRED COMPONENTS system program_options)
+    find_package(Boost 1.66.0 REQUIRED COMPONENTS program_options)
     include_directories(${Boost_INCLUDE_DIR})
     target_link_libraries(trojan ${Boost_LIBRARIES})
     if(MSVC)
EOF

        # 3. 完整 ASIO/Timer 兼容性补丁 (用户提供)
        cat > "$trojan_dir/patches/020-fix-boost-1.86-compatibility.patch" << 'EOF'
--- a/src/core/service.cpp
+++ b/src/core/service.cpp
@@ -547,7 +547,7 @@
             int ttl         = -1;
 
             targetdst = recv_tproxy_udp_msg((int)udp_socket.native_handle(), udp_recv_endpoint,
-              boost::asio::buffer_cast<char*>(udp_read_buf.prepare(config.get_udp_recv_buf())), read_length, ttl);
+              const_cast<char*>(static_cast<const char*>(udp_read_buf.prepare(config.get_udp_recv_buf()).data())), read_length, ttl);
 
             length = read_length < 0 ? 0 : read_length;
             udp_read_buf.commit(length);
--- a/src/core/utils.cpp
+++ b/src/core/utils.cpp
@@ -59,8 +59,8 @@
         return 0;
     }
 
-    auto* dest      = boost::asio::buffer_cast<uint8_t*>(target.prepare(n));
-    const auto* src = boost::asio::buffer_cast<const uint8_t*>(append_buf.data()) + start;
+    auto* dest      = static_cast<uint8_t*>(target.prepare(n).data());
+    const auto* src = static_cast<const uint8_t*>(append_buf.data().data()) + start;
     memcpy(dest, src, n);
     target.commit(n);
     return n;
@@ -102,7 +102,7 @@
 size_t streambuf_append(boost::asio::streambuf& target, char append_char) {
     _guard;
     const size_t char_length = sizeof(char);
-    auto cp = gsl::span<char>(boost::asio::buffer_cast<char*>(target.prepare(char_length)), char_length);
+    auto cp = gsl::span<char>(static_cast<char*>(target.prepare(char_length).data()), char_length);
     cp[0]   = append_char;
     target.commit(char_length);
     return char_length;
@@ -137,7 +137,7 @@
 
 std::string_view streambuf_to_string_view(const boost::asio::streambuf& target) {
     _guard;
-    return std::string_view(boost::asio::buffer_cast<const char*>(target.data()), target.size());
+    return std::string_view(static_cast<const char*>(target.data().data()), target.size());
     _unguard;
 }
 
--- a/src/session/session.cpp
+++ b/src/session/session.cpp
@@ -40,7 +40,7 @@
     s_total_session_count--;
     _log_with_date_time_ALL((is_udp_forward_session() ? "[udp] ~" : "[tcp] ~") + string(session_name) +
                             " called, current all sessions:  " + to_string(s_total_session_count));
-};
+}
 
 int Session::get_udp_timer_timeout_val() const { return get_config().get_udp_timeout(); }
 
@@ -67,22 +69,16 @@
         udp_gc_timer_checker = time(nullptr);
     }
 
-    boost::system::error_code ec;
-    udp_gc_timer.cancel(ec);
-    if (ec) {
-        output_debug_info_ec(ec);
-        destroy();
-        return;
-    }
+    udp_gc_timer.cancel();
 
     udp_gc_timer.expires_after(chrono::seconds(timeout));
     auto self = shared_from_this();
-    udp_gc_timer.async_wait([this, self, timeout](const boost::system::error_code error) {
+    udp_gc_timer.async_wait([this, self, timeout](const boost::system::error_code& error) {
         _guard;
         if (!error) {
             auto curr = time(nullptr);
             if (curr - udp_gc_timer_checker < timeout) {
-                auto diff            = int(timeout - (curr - udp_gc_timer_checker));
+                auto diff = timeout - (curr - udp_gc_timer_checker);
                 udp_gc_timer_checker = 0;
                 udp_timer_async_wait(diff);
                 return;
@@ -90,6 +86,8 @@
 
             _log_with_date_time("session_id: " + to_string(get_session_id()) + " UDP session timeout");
             destroy();
+        } else if (error != boost::asio::error::operation_aborted) {
+            output_debug_info_ec(error);
         }
         _unguard;
     });
@@ -99,14 +97,13 @@
 
 void Session::udp_timer_cancel() {
     _guard;
+
     if (udp_gc_timer_checker == 0) {
         return;
     }
 
-    boost::system::error_code ec;
-    udp_gc_timer.cancel(ec);
-    if (ec) {
-        output_debug_info_ec(ec);
-    }
+    udp_gc_timer.cancel();
+
+    udp_gc_timer_checker = 0;
     _unguard;
 }
EOF
    fi
}
