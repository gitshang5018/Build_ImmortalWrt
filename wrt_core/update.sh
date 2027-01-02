#!/usr/bin/env bash

set -e
set -o errexit
set -o errtrace

error_handler() {
    echo "Error occurred in script at line: ${BASH_LINENO[0]}, command: '${BASH_COMMAND}'"
}

trap 'error_handler' ERR

REPO_URL=$1
REPO_BRANCH=$2
BUILD_DIR=$3
COMMIT_HASH=$4

# Convert BUILD_DIR to absolute path
if [[ "$BUILD_DIR" != /* ]]; then
    BUILD_DIR="$(pwd)/$BUILD_DIR"
fi

FEEDS_CONF="feeds.conf.default"
GOLANG_REPO="https://github.com/sbwml/packages_lang_golang"
# 27.x 对应 Go 1.27.3。必须 >= 1.27，否则 feeds/small8 的 xray-core
# （go.mod 声明 go 1.27）会在 GOTOOLCHAIN=local 下编译失败。
GOLANG_BRANCH="27.x"
NODE_PREBUILT_REPO="https://github.com/sbwml/feeds_packages_lang_node-prebuilt"
THEME_SET="argon"
LAN_ADDR="10.10.10.1"

if [[ "${BUILD_DEVICE:-}" == "gehua_ghl-r-001_immwrt" ]]; then
    THEME_SET="bootstrap"
fi

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
BASE_PATH=${BASE_PATH:-$SCRIPT_DIR}

source "$SCRIPT_DIR/modules/general.sh"
source "$SCRIPT_DIR/modules/feeds.sh"
source "$SCRIPT_DIR/modules/packages.sh"
source "$SCRIPT_DIR/modules/system.sh"
source "$SCRIPT_DIR/modules/cups.sh"
source "$SCRIPT_DIR/modules/docker.sh"


# ppe-nss 型号 (OpenWrt main + Linux 7.3) 跳过 VIKINGYFY 树专用/未选插件的同步:
# homeproxy/node 预编译/affinity/cpuusage/timecontrol/quickfile/diskman/adguardhome
# 均未被该型号配置选中或与上游 PPE 调优冲突; opkg distfeeds 是 ImmortalWrt 24.10 源,
# 与 7.3 内核不匹配; kconfig 递归依赖 sed 与 opkg/quectel 补丁是 ImmortalWrt 树专用。
# 通用项保留: custom_task、wrt-release、OTA 包、LAN 地址、MosDNS、PassWall、主题等。
is_ppenss_device() {
    [[ "${BUILD_DEVICE:-}" == "jdcloud_ipq60xx_ppenss" ]]
}

main() {
    clone_repo
    clean_up
    reset_feeds_conf
    
    group_start "正在更新源并安装依赖"
    update_feeds
    remove_unwanted_packages
    remove_tweaked_packages
    is_ppenss_device || update_homeproxy
    fix_default_set
    fix_miniupnpd
    update_golang
    verify_golang_version
    is_ppenss_device || update_node
    update_mosdns
    change_dnsmasq2full
    fix_mk_def_depends
    update_default_lan_addr
    remove_something_nss_kmod
    is_ppenss_device || update_affinity_script
    # fix_mkpkg_format_invalid
    is_ppenss_device || change_cpuusage
    update_tcping
    add_ax6600_led
    set_custom_task
    apply_passwall_tweaks
    update_nss_pbuf_performance
    set_build_signature
    set_wrt_release
    update_nss_diag
    update_menu_location
    fix_compile_coremark
    update_dnsmasq_conf
    add_backup_info_to_sysupgrade
    update_mosdns_deconfig
    update_oaf_deconfig
    is_ppenss_device || add_timecontrol
    is_ppenss_device || add_quickfile
    update_lucky
    if is_ppenss_device; then fix_oaf_string_h; fix_oaf_strncpy; fix_oaf_netfilter_h; fix_vlmcsd_mirror_hash; add_fullcone_support; patch_luci_ppenss; fi
    fix_trojan_plus
    fix_rust_compile_error
    fix_shadowsocksr_libev_gcc15
    export_gomem_for_services
    update_smartdns
    update_openclash
    is_ppenss_device || update_diskman
    if [[ "${DOCKER_STACK_REQUESTED:-1}" == "1" ]]; then
        update_dockerman
    else
        log_info "未启用 Docker/Dockerman，跳过 dockerman 源同步。"
    fi
    set_nginx_default_config
    update_uwsgi_limit_as
    case "${THEME_SET,,}" in
        argon)
            update_argon
            ;;
        design)
            update_design
            ;;
        *)
            log_info "未配置额外主题更新: $THEME_SET"
            ;;
    esac
    update_nginx_ubus_module
    check_default_settings
    is_ppenss_device || install_opkg_distfeeds
    fix_easytier_mk
    remove_attendedsysupgrade
    is_ppenss_device || fix_kconfig_recursive_dependency
    fix_kmod_nf_ipt_file_clash
    install_feeds
    normalize_luci_theme_dependencies
    if [[ "${DOCKER_STACK_REQUESTED:-1}" == "1" ]]; then
        update_docker_stack
    else
        log_info "未启用 Docker/Dockerman，跳过 Docker 栈版本同步。"
    fi
    fix_cups_libcups_avahi_depends
    fix_easytier_lua
    is_ppenss_device || update_adguardhome
    update_script_priority
    update_geoip
    fix_openssl_ktls
    is_ppenss_device || fix_opkg_check
    is_ppenss_device || fix_quectel_cm
    install_pbr_cmcc
    fix_pbr_ip_forward
    fix_ath11k_nss_timer_api
    add_ath11k_csa_group_keys_fix
    add_ath11k_recovery_country_fix
    add_ath11k_rx_skb_leak_fix
    add_ath11k_defrag_tailroom_fix
    add_ath11k_lazy_monitor_buffers
    inject_gomem_procd_env
    if [ -d "$BASE_PATH/../package" ]; then
        log_info "正在同步本地自定义软件包 (aerowrt 等) 至构建树: $BUILD_DIR/package"
        mkdir -p "$BUILD_DIR/package"
        cp -rf "$BASE_PATH/../package/"* "$BUILD_DIR/package/"
    fi
    # apply_hash_fixes
    log_success "所有组件更新完成"
    group_end
}

main "$@"
