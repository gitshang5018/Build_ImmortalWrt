#!/usr/bin/env bash

set -e

# Determine wrt_core path
if [ -d "wrt_core" ]; then
    WRT_CORE_PATH="wrt_core"
elif [ -d "../wrt_core" ]; then
    WRT_CORE_PATH="../wrt_core"
else
    echo "Error: wrt_core directory not found!"
    exit 1
fi

BASE_PATH=$(cd "$WRT_CORE_PATH" && pwd)
source "$BASE_PATH/modules/general.sh"

Dev=$1
Build_Mod=$2

SUPPORTED_DEVS=()

dump_build_failure_logs() {
    local log_dir="logs/package"
    local log_file

    echo "======== 最近的包编译日志 ========"
    if [[ -d "$log_dir" ]]; then
        find "$log_dir" -type f -printf '%T@ %p\n' 2>/dev/null | sort -nr | head -n 8 | while read -r _ log_file; do
            echo "-------- $log_file --------"
            tail -n 160 "$log_file" || true
        done
    else
        echo "未找到 $log_dir 目录。"
    fi

    echo "======== 关键错误索引 ========"
    find logs -type f 2>/dev/null | xargs grep -nEi '(^|[^[:alpha:]])(error|failed|undefined reference|no such file|cannot find|conflicts with|not found)([^[:alpha:]]|$)' 2>/dev/null | tail -n 120 || true
}

collect_supported_devs() {
    local ini_file
    local dev_key
    local IFS

    SUPPORTED_DEVS=()

    for ini_file in "$BASE_PATH"/compilecfg/*.ini; do
        [[ -f "$ini_file" ]] || continue

        dev_key=$(basename "$ini_file" .ini)
        if [[ -f "$BASE_PATH/deconfig/$dev_key.config" ]]; then
            SUPPORTED_DEVS+=("$dev_key")
        fi
    done

    if [[ ${#SUPPORTED_DEVS[@]} -eq 0 ]]; then
        return
    fi

    IFS=$'\n' SUPPORTED_DEVS=($(printf '%s\n' "${SUPPORTED_DEVS[@]}" | LC_ALL=C sort))
}

print_usage() {
    echo "Usage: $0 <device> [debug]"
}

print_supported_devs() {
    local index

    echo "Supported devices:"
    for ((index = 0; index < ${#SUPPORTED_DEVS[@]}; index++)); do
        printf "  %d) %s\n" "$((index + 1))" "${SUPPORTED_DEVS[index]}"
    done
}

prompt_select_dev() {
    local input
    local selected_index

    while true; do
        print_supported_devs
        printf "Select device by number (q to quit): "

        if ! read -r input; then
            echo
            echo "Cancelled."
            exit 1
        fi

        if [[ "$input" =~ ^[[:space:]]*[qQ][[:space:]]*$ ]]; then
            echo "Cancelled."
            exit 1
        fi

        if [[ "$input" =~ ^[[:space:]]*([0-9]+)[[:space:]]*$ ]]; then
            selected_index=${BASH_REMATCH[1]}
            if ((selected_index >= 1 && selected_index <= ${#SUPPORTED_DEVS[@]})); then
                Dev=${SUPPORTED_DEVS[selected_index - 1]}
                return
            fi
        fi

        echo "Invalid selection. Please enter a number between 1 and ${#SUPPORTED_DEVS[@]}."
    done
}

prompt_select_build_mode() {
    local input

    while true; do
        echo "Build mode:"
        echo "  1) normal"
        echo "  2) debug"
        printf "Select build mode (1-2, q to quit): "

        if ! read -r input; then
            echo
            echo "Cancelled."
            exit 1
        fi

        if [[ "$input" =~ ^[[:space:]]*[qQ][[:space:]]*$ ]]; then
            echo "Cancelled."
            exit 1
        fi

        if [[ "$input" =~ ^[[:space:]]*1[[:space:]]*$ ]]; then
            Build_Mod=""
            return
        fi

        if [[ "$input" =~ ^[[:space:]]*2[[:space:]]*$ ]]; then
            Build_Mod="debug"
            return
        fi

        echo "Invalid selection. Please enter 1 or 2."
    done
}

is_interactive_terminal() {
    [[ -t 0 && -t 1 ]]
}

if [[ $# -eq 0 ]]; then
    collect_supported_devs

    if [[ ${#SUPPORTED_DEVS[@]} -eq 0 ]]; then
        log_error "错误：未发现支持的设备。"
        exit 1
    fi

    if ! is_interactive_terminal; then
        print_usage
        print_supported_devs
        exit 1
    fi

    prompt_select_dev

    if [[ -z $Build_Mod ]]; then
        prompt_select_build_mode
    fi
fi

log_info "目标设备: ${GREEN}$Dev${NC}"
log_info "构建模式: ${GREEN}${Build_Mod:-normal}${NC}"

CONFIG_FILE="$BASE_PATH/deconfig/$Dev.config"
INI_FILE="$BASE_PATH/compilecfg/$Dev.ini"

if [[ ! -f $CONFIG_FILE ]]; then
    echo "Config not found: $CONFIG_FILE"
    exit 1
fi

if [[ ! -f $INI_FILE ]]; then
    echo "INI file not found: $INI_FILE"
    exit 1
fi

read_ini_by_key() {
    local key=$1
    awk -F"=" -v key="$key" '$1 == key {print $2}' "$INI_FILE"
}

config_requests_docker_stack() {
    grep -Eq '^(CONFIG_PACKAGE_luci-app-dockerman|CONFIG_PACKAGE_dockerd|CONFIG_PACKAGE_docker|CONFIG_PACKAGE_containerd)=[ym]' "$CONFIG_FILE"
}

append_config_fragment() {
    local fragment_path="$1"
    local target_config="$BASE_PATH/../$BUILD_DIR/.config"
    local symbol

    while IFS= read -r symbol; do
        sed -i "/^${symbol}=.*/d; /^# ${symbol} is not set/d" "$target_config"
    done < <(sed -nE 's/^(# )?(CONFIG_[-A-Za-z0-9_+.]+)(=.*| is not set)$/\2/p' "$fragment_path" | sort -u)

    cat "$fragment_path" >> "$target_config"
}

disable_docker_stack_packages() {
    local config_path="$1"
    local pkg

    for pkg in luci-app-dockerman luci-i18n-dockerman-zh-cn dockerd docker containerd runc tini; do
        sed -i "/^CONFIG_PACKAGE_${pkg}=.*/d; /^# CONFIG_PACKAGE_${pkg} is not set/d" "$config_path"
        echo "# CONFIG_PACKAGE_${pkg} is not set" >> "$config_path"
    done
}

disable_config_symbols() {
    local config_path="$1"
    shift
    local symbol

    for symbol in "$@"; do
        sed -i "/^${symbol}=.*/d; /^# ${symbol} is not set/d" "$config_path"
        echo "# ${symbol} is not set" >> "$config_path"
    done
}

remove_uhttpd_dependency() {
    local config_path="$BASE_PATH/../$BUILD_DIR/.config"
    local luci_makefile_path="$BASE_PATH/../$BUILD_DIR/feeds/luci/collections/luci/Makefile"

    #if grep -q "CONFIG_PACKAGE_luci-app-quickfile=y" "$config_path"; then
    #    if [ -f "$luci_makefile_path" ]; then
    #        sed -i '/luci-light/d' "$luci_makefile_path"
    #        echo "Removed uhttpd (luci-light) dependency as luci-app-quickfile (nginx) is enabled."
    #    fi
    #fi
}

get_file_size_bytes() {
    local file="$1"
    local size

    if size=$(stat -c%s "$file" 2>/dev/null); then
        printf '%s\n' "$size"
        return 0
    fi

    wc -c < "$file" | tr -d '[:space:]'
}

enforce_gehua_firmware_size() {
    [[ "$Dev" == "gehua_ghl-r-001_immwrt" ]] || return 0

    local max_kib=${GEHUA_MAX_IMAGE_KIB:-32448}
    local max_bytes=$((max_kib * 1024))
    local failed=0
    local found=0
    local image
    local size
    local size_kib

    while IFS= read -r -d '' image; do
        found=1
        size=$(get_file_size_bytes "$image")
        [[ -n "$size" ]] || continue
        size_kib=$(((size + 1023) / 1024))

        if (( size > max_bytes )); then
            log_error "Gehua firmware exceeds the ${max_kib} KiB image limit: $(basename "$image") is ${size_kib} KiB."
            failed=1
        else
            log_success "Gehua firmware size OK: $(basename "$image") is ${size_kib} KiB <= ${max_kib} KiB."
        fi
    done < <(find "$FIRMWARE_DIR" -maxdepth 1 -type f \( -name "*gehua*.bin" -o -name "*ghl-r-001*.bin" \) -print0)

    if (( found == 0 )); then
        log_warn "No Gehua firmware image was found for size verification."
    fi

    if (( failed != 0 )); then
        log_error "Refusing to publish an image larger than the Gehua firmware partition budget."
        return 1
    fi
}

apply_config() {
    \cp -f "$CONFIG_FILE" "$BASE_PATH/../$BUILD_DIR/.config"
    
    # 目标匹配必须锚定 CONFIG 行: sbe1v1k 注释含 ipq60xx 字样曾误触发追加
    # nss.config (ath11k NSS 符号被 defconfig 丢弃, run 52737791972)
    # ppe-nss 型号不追加 nss.config: 片段含 VIKINGYFY 树的 -ddwrt 固件符号,
    # OpenWrt main 树不存在; 其 NSS 符号已写在 jdcloud_ipq60xx_ppenss.config
    if [[ "$Dev" != "jdcloud_ipq60xx_ppenss" ]] &&
        grep -qE "^CONFIG_TARGET_qualcommax_(ipq60xx|ipq807x)=y" "$BASE_PATH/../$BUILD_DIR/.config" &&
        ! grep -q "CONFIG_GIT_MIRROR" "$BASE_PATH/../$BUILD_DIR/.config"; then
        append_config_fragment "$BASE_PATH/deconfig/nss.config"
    fi

    if [[ "$Dev" == "gehua_ghl-r-001_immwrt" ]]; then
        log_info "Using compact profile for Gehua GHL-R-001; skip shared heavy fragments."
    else
        append_config_fragment "$BASE_PATH/deconfig/compile_base.config"
    fi

    if [[ "${DOCKER_STACK_REQUESTED:-0}" == "1" ]]; then
        append_config_fragment "$BASE_PATH/deconfig/docker_deps.config"
    else
        log_info "Docker stack is not requested by $Dev; skip docker_deps.config."
    fi

    if [[ "$Dev" == "gehua_ghl-r-001_immwrt" ]]; then
        :
    elif grep -q "CONFIG_TARGET_qualcommax_ipq60xx=y" "$BASE_PATH/../$BUILD_DIR/.config" || [[ "$Dev" == "p2w_r619ac-128m_immwrt" ]]; then
        log_info "Using proxy_lite.config for $Dev."
        append_config_fragment "$BASE_PATH/deconfig/proxy_lite.config"
    else
        append_config_fragment "$BASE_PATH/deconfig/proxy.config"
    fi

    if [[ "${DOCKER_STACK_REQUESTED:-0}" != "1" ]]; then
        disable_docker_stack_packages "$BASE_PATH/../$BUILD_DIR/.config"
    fi
    
    # Remove heavy plugins for specific devices
    if [[ "$Dev" == "gehua_ghl-r-001_immwrt" ]]; then
        echo "Detect low-flash device ($Dev, 32M), removing heavy and non-essential packages..."

        sed -i 's/CONFIG_PACKAGE_luci-app-smartdns=y/# CONFIG_PACKAGE_luci-app-smartdns is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-app-adguardhome=y/# CONFIG_PACKAGE_luci-app-adguardhome is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-app-dockerman=y/# CONFIG_PACKAGE_luci-app-dockerman is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn=y/# CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-app-samba4=y/# CONFIG_PACKAGE_luci-app-samba4 is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        disable_docker_stack_packages "$BASE_PATH/../$BUILD_DIR/.config"
        echo "# CONFIG_PACKAGE_luci-app-dockerman is not set" >> "$BASE_PATH/../$BUILD_DIR/.config"
        echo "# CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn is not set" >> "$BASE_PATH/../$BUILD_DIR/.config"

        disable_config_symbols "$BASE_PATH/../$BUILD_DIR/.config" \
            CONFIG_PACKAGE_luci-app-lucky \
            CONFIG_PACKAGE_luci-app-oaf \
            CONFIG_PACKAGE_luci-app-easytier \
            CONFIG_PACKAGE_luci-app-openclash \
            CONFIG_PACKAGE_luci-app-passwall_INCLUDE_Haproxy \
            CONFIG_PACKAGE_luci-app-passwall_INCLUDE_Xray \
            CONFIG_PACKAGE_luci-app-ssr-plus \
            CONFIG_PACKAGE_luci-app-ssr-plus_INCLUDE_Xray \
            CONFIG_PACKAGE_luci-app-ssr-plus_INCLUDE_Socks5_Proxy \
            CONFIG_PACKAGE_luci-app-ssr-plus_INCLUDE_Socks_Server \
            CONFIG_PACKAGE_luci-app-pbr \
            CONFIG_PACKAGE_luci-app-smartdns \
            CONFIG_PACKAGE_luci-app-unblockneteasemusic \
            CONFIG_PACKAGE_luci-app-ttyd \
            CONFIG_PACKAGE_luci-app-vlmcsd \
            CONFIG_PACKAGE_luci-theme-argon \
            CONFIG_PACKAGE_luci-theme-design \
            CONFIG_PACKAGE_smartdns \
            CONFIG_PACKAGE_v2ray-geodata \
            CONFIG_PACKAGE_v2ray-geoip \
            CONFIG_PACKAGE_v2ray-geosite \
            CONFIG_PACKAGE_v2dat \
            CONFIG_PACKAGE_xray-core \
            CONFIG_PACKAGE_mihomo \
            CONFIG_PACKAGE_haproxy \
            CONFIG_PACKAGE_easytier \
            CONFIG_PACKAGE_lucky \
            CONFIG_PACKAGE_oaf \
            CONFIG_PACKAGE_open-app-filter \
            CONFIG_PACKAGE_coremark \
            CONFIG_COREMARK_OPTIMIZE_O3 \
            CONFIG_COREMARK_ENABLE_MULTITHREADING
    elif [[ "$Dev" == "p2w_r619ac-128m_immwrt" ]]; then
        echo "Tune packages for p2w_r619ac-128m (128M NAND Flash, 512M RAM)..."
        # 移除不适合 717MHz A7 弱算力平台的重型服务 (Docker/Samba/AdGuardHome/OAF)，保留轻量实用的代理与加速
        sed -i 's/CONFIG_PACKAGE_luci-app-adguardhome=y/# CONFIG_PACKAGE_luci-app-adguardhome is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-app-dockerman=y/# CONFIG_PACKAGE_luci-app-dockerman is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn=y/# CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        sed -i 's/CONFIG_PACKAGE_luci-app-samba4=y/# CONFIG_PACKAGE_luci-app-samba4 is not set/g' "$BASE_PATH/../$BUILD_DIR/.config"
        disable_docker_stack_packages "$BASE_PATH/../$BUILD_DIR/.config"
        echo "# CONFIG_PACKAGE_luci-app-dockerman is not set" >> "$BASE_PATH/../$BUILD_DIR/.config"
        echo "# CONFIG_PACKAGE_luci-i18n-dockerman-zh-cn is not set" >> "$BASE_PATH/../$BUILD_DIR/.config"

        disable_config_symbols "$BASE_PATH/../$BUILD_DIR/.config" \
            CONFIG_PACKAGE_luci-app-samba4 \
            CONFIG_PACKAGE_samba4-server \
            CONFIG_PACKAGE_samba4-libs \
            CONFIG_PACKAGE_luci-app-oaf \
            CONFIG_PACKAGE_kmod-oaf \
            CONFIG_PACKAGE_open-app-filter

        # IPQ4019 为 4 核架构，校准 CoreMark 跑分测试线程数
        sed -i 's/CONFIG_COREMARK_NUMBER_OF_THREADS=6/CONFIG_COREMARK_NUMBER_OF_THREADS=4/g' "$BASE_PATH/../$BUILD_DIR/.config"
    fi
}

# defconfig 后校验: 记录生成前 .config 中显式 =y 的符号 (设备配置 + 各片段, 已含各机型的禁用调整),
# defconfig 之后若不再是 =y (上游不存在/已改名/依赖不满足), 打印警告但不中断构建。
# 旧版 nss.config 的 kmod-qca-nss-drv-* 等符号正是这样被静默丢弃的。
snapshot_requested_symbols() {
    grep -E '^CONFIG_[^=]+=y$' "$1" | sed 's/=y$//' | LC_ALL=C sort -u >"$2"
}

warn_dropped_symbols() {
    local requested="$1" config="$2" dropped sym
    dropped=$(grep -E '^CONFIG_[^=]+=y$' "$config" | sed 's/=y$//' | LC_ALL=C sort -u | LC_ALL=C comm -23 "$requested" -)
    if [[ -z "$dropped" ]]; then
        log_info "配置校验通过: 所有显式 =y 选项在 defconfig 后均保留。"
        return 0
    fi
    log_warn "以下显式 =y 选项在 make defconfig 后丢失 (上游不存在/已改名/依赖不满足), 请核对 deconfig 片段:"
    while IFS= read -r sym; do
        echo "  - $sym"
        if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
            echo "::warning title=defconfig 丢失选项::$sym"
        fi
    done <<<"$dropped"
    return 0
}

REPO_URL=$(read_ini_by_key "REPO_URL")
REPO_BRANCH=$(read_ini_by_key "REPO_BRANCH")
REPO_BRANCH=${REPO_BRANCH:-main}
BUILD_DIR=$(read_ini_by_key "BUILD_DIR")
COMMIT_HASH=$(read_ini_by_key "COMMIT_HASH")
COMMIT_HASH=${COMMIT_HASH:-none}

if [[ -d action_build ]]; then
    BUILD_DIR="action_build"
fi

if config_requests_docker_stack; then
    export DOCKER_STACK_REQUESTED=1
else
    export DOCKER_STACK_REQUESTED=0
fi
export BUILD_DEVICE="$Dev"

"$BASE_PATH/update.sh" "$REPO_URL" "$REPO_BRANCH" "$BUILD_DIR" "$COMMIT_HASH"

group_start "正在生成配置文件"
apply_config
remove_uhttpd_dependency

cd "$BASE_PATH/../$BUILD_DIR"
REQUESTED_SYMBOLS_FILE=$(mktemp)
snapshot_requested_symbols ".config" "$REQUESTED_SYMBOLS_FILE"
log_info "执行 make defconfig..."
make defconfig > /dev/null
warn_dropped_symbols "$REQUESTED_SYMBOLS_FILE" ".config"
\rm -f "$REQUESTED_SYMBOLS_FILE"
group_end

if grep -qE "^CONFIG_TARGET_x86_64=y" "$CONFIG_FILE"; then
    DISTFEEDS_PATH="$BASE_PATH/../$BUILD_DIR/package/emortal/default-settings/files/99-distfeeds.conf"
    if [ -d "${DISTFEEDS_PATH%/*}" ] && [ -f "$DISTFEEDS_PATH" ]; then
        sed -i 's/aarch64_cortex-a53/x86_64/g' "$DISTFEEDS_PATH"
    fi
fi

if [[ $Build_Mod == "debug" ]]; then
    exit 0
fi

TARGET_DIR="$BASE_PATH/../$BUILD_DIR/bin/targets"
if [[ -d $TARGET_DIR ]]; then
    find "$TARGET_DIR" -type f \( -name "*.bin" -o -name "*.manifest" -o -name "*efi.img.gz" -o -name "*.itb" -o -name "*.fip" -o -name "*.ubi" -o -name "*rootfs.tar.gz" -o -name "*sysupgrade*" -o -name "sha256sums" \) -exec rm -f {} +
fi

group_start "正在下载依赖包"
log_info "执行 make download..."
# 源站瞬时失败 (如 git.codelinaro.org 的 ath11k-firmware, run 52760613157
# download 阶段报错但编译阶段自愈) 不应拖垮整轮: 失败重试一次再继续,
# 仍失败也继续编译 (缺的源码会在编译阶段再次尝试下载并明确报错定位)。
make download -j$(($(nproc) * 2)) || {
    log_info "make download 失败, 重试一次..."
    make download -j$(($(nproc) * 2)) || log_info "make download 重试仍失败, 继续编译定位"
}
group_end

group_start "正在编译固件 (这可能需要较长时间)"
log_info "使用多核编译: -j$(($(nproc) + 1))"
if make -j$(($(nproc) + 1)); then
    log_success "固件编译成功！"
else
    # 并行编译偶发失败多为依赖竞态, 先多核重试一次; 仍失败才用 -j1 V=s 定位,
    # 避免剩余所有包单线程编译拖到 Actions 6 小时超时
    log_warn "多核编译失败，先多核重试一次..."
    if make -j$(nproc); then
        log_success "重试编译成功！"
    else
        log_warn "重试仍失败，切换单核详细输出模式定位错误..."
        if ! make -j1 V=s; then
            dump_build_failure_logs
            exit 1
        fi
    fi
fi
group_end

FIRMWARE_DIR="$BASE_PATH/../firmware"
\rm -rf "$FIRMWARE_DIR"
mkdir -p "$FIRMWARE_DIR"
find "$TARGET_DIR" -type f \( -name "*.bin" -o -name "*.manifest" -o -name "*efi.img.gz" -o -name "*.itb" -o -name "*.fip" -o -name "*.ubi" -o -name "*rootfs.tar.gz" -o -name "*sysupgrade*" -o -name "sha256sums" \) -exec cp -f {} "$FIRMWARE_DIR/" \;
\rm -f "$BASE_PATH/../firmware/Packages.manifest" 2>/dev/null
verify_firmware_artifacts "$Dev" "$FIRMWARE_DIR"
enforce_gehua_firmware_size

# 此时 cwd 已是构建目录, 原 [[ -d action_build ]] 相对路径恒为假, make clean 从不执行;
# 改为按仓库根目录判断 (与上面选择 BUILD_DIR=action_build 的条件一致)。清理失败不影响已产出的固件。
if [[ -d "$BASE_PATH/../action_build" ]]; then
    make clean || log_warn "make clean 失败, 忽略。"
fi
