#!/bin/bash
set -e

# 显式指定 /tmp: Git Bash 的默认临时目录是 Windows 风格路径, 反斜杠会被后续 sed 替换吞掉
TMP_DIR=$(mktemp -d /tmp/wb-wifi-test.XXXXXX 2>/dev/null) || TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

mkdir -p "$TMP_DIR/tmp/sysinfo" "$TMP_DIR/bin"

# 有状态的 uci 桩: 以 key=value 行存于 $UCI_DB (后写覆盖前写), 记录所有 set 到 $UCI_OUT。
# get 不存在的键返回 1, 以便验证 "radio 未生成时不得被消费" 的逻辑。
cat <<'EOF' > "$TMP_DIR/bin/uci"
#!/bin/bash
[ "$1" = "-q" ] && shift
uci_apply_set() {
    local kv="$1" k v
    k="${kv%%=*}"; v="${kv#*=}"
    v="${v#\"}"; v="${v%\"}"; v="${v#\'}"; v="${v%\'}"
    echo "$k=$v" >> "$UCI_DB"
}
case "$1" in
get)
    awk -v k="$2" 'index($0, k "=") == 1 { v = substr($0, length(k) + 2); f = 1 } END { if (f) print v; else exit 1 }' "$UCI_DB" || exit 1
    ;;
batch)
    while IFS= read -r line; do
        echo "$line" >> "$UCI_OUT"
        case "$line" in set\ *) uci_apply_set "${line#set }" ;; esac
    done
    ;;
set)
    echo "set $2" >> "$UCI_OUT"
    uci_apply_set "$2"
    ;;
esac
exit 0
EOF
chmod +x "$TMP_DIR/bin/uci"

# ubus 桩: 模拟 netifd 未运行 (S10 / hotplug 早期), 脚本不应调用 wifi reload
cat <<'EOF' > "$TMP_DIR/bin/ubus"
#!/bin/sh
exit 1
EOF
chmod +x "$TMP_DIR/bin/ubus"

export PATH="$TMP_DIR/bin:$PATH"
export UCI_OUT="$TMP_DIR/uci_out.txt"
export UCI_DB="$TMP_DIR/uci_db.txt"
export CUSTOM_WIFI_LOCK="$TMP_DIR/custom-wifi.lck"

# 生成 wireless 初始状态: seed_radios <加密> <密码> <radio 序号...>
seed_radios() {
    local enc="$1" key="$2" r
    shift 2
    : > "$UCI_DB"
    for r in "$@"; do
        echo "wireless.radio$r=wifi-device" >> "$UCI_DB"
        echo "wireless.default_radio$r=wifi-iface" >> "$UCI_DB"
        echo "wireless.default_radio$r.encryption=$enc" >> "$UCI_DB"
        echo "wireless.default_radio$r.key=$key" >> "$UCI_DB"
    done
}

# 1. 测试 AX1800 Pro / Arthur
echo "jdcloud,ax1800-pro" > "$TMP_DIR/tmp/sysinfo/board_name"
sed "s#/tmp/sysinfo/board_name#$TMP_DIR/tmp/sysinfo/board_name#g" wrt_core/patches/992_set-wifi-uci.sh > "$TMP_DIR/test_run.sh"

seed_radios none '' 0 1
> "$UCI_OUT"
bash "$TMP_DIR/test_run.sh"

echo "=== 检查 AX1800 Pro UCI 输出 ==="
grep -q "set wireless.radio0.channel=\"149\"" "$UCI_OUT" || { echo "FAIL: radio0 channel 错误"; exit 1; }
grep -q "set wireless.radio1.channel=\"1\"" "$UCI_OUT" || { echo "FAIL: radio1 channel 错误"; exit 1; }
grep -q "set wireless.radio0.mu_beamformer='1'" "$UCI_OUT" || { echo "FAIL: 缺少 mu_beamformer"; exit 1; }
grep -q "set wireless.default_radio0.ieee80211k='1'" "$UCI_OUT" || { echo "FAIL: 缺少 ieee80211k"; exit 1; }
grep -q "set wireless.default_radio0.bss_transition='1'" "$UCI_OUT" || { echo "FAIL: 缺少 bss_transition"; exit 1; }
grep -q "set wireless.default_radio0.ieee80211w='0'" "$UCI_OUT" || { echo "FAIL: ieee80211w 应为 0 保证全设备兼容"; exit 1; }
grep -q "set wireless.radio1.noscan='1'" "$UCI_OUT" || { echo "FAIL: 缺少 2.4G noscan"; exit 1; }

# Wi-Fi 6 空口公平调度 (ATF).
# 层级是关键: airtime_mode 属 wifi-device(radio) 段, 写在 wifi-iface 段 hostapd 不会读
# (见 files-ucode/usr/share/ucode/wifi/hostapd.uc 的 device 级 generate()).
grep -q "set wireless.radio0.airtime_mode=" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 airtime_mode (ATF, 必须写在 wifi-device 段)"; exit 1; }
grep -q "set wireless.radio1.airtime_mode=" "$UCI_OUT" || { echo "FAIL: 缺少 radio1 airtime_mode (ATF, 必须写在 wifi-device 段)"; exit 1; }
! grep -q "set wireless.default_radio0.airtime_mode=" "$UCI_OUT" || { echo "FAIL: airtime_mode 写在 wifi-iface 段不会生效"; exit 1; }
! grep -q "set wireless.default_radio1.airtime_mode=" "$UCI_OUT" || { echo "FAIL: airtime_mode 写在 wifi-iface 段不会生效"; exit 1; }
# 配套的 BSS 权重属 wifi-iface 段, 由 ap.uc 读取
grep -q "set wireless.default_radio0.airtime_bss_weight='1'" "$UCI_OUT" || { echo "FAIL: 缺少 airtime_bss_weight=1 (ATF BSS 权重, wifi-iface 段)"; exit 1; }
grep -q "set wireless.default_radio1.airtime_bss_weight='1'" "$UCI_OUT" || { echo "FAIL: 缺少 2.4G airtime_bss_weight=1"; exit 1; }

# Wi-Fi 6 (HE) 显式波束成形; TWT 保持默认关闭 (he_twt_required 会强制 STA 支持 TWT)
grep -q "set wireless.radio0.he_su_beamformer='1'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_su_beamformer"; exit 1; }
grep -q "set wireless.radio0.he_su_beamformee='1'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_su_beamformee"; exit 1; }
grep -q "set wireless.radio0.he_mu_beamformer='1'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_mu_beamformer"; exit 1; }
# he_twt_responder 不在 mac80211.sh 的 config_add_boolean 列表中, 属无效 UCI 键
! grep -q "he_twt_responder" "$UCI_OUT" || { echo "FAIL: 包含无效 UCI 键 he_twt_responder (上游只读 he_twt_required)"; exit 1; }
! grep -q "he_twt_required" "$UCI_OUT" || { echo "FAIL: 不应开启 he_twt_required, 会要求 STA 强制支持 TWT"; exit 1; }

# 5G BSS Coloring 与空间复用 (必须包含 he_bss_color_enabled='1' 触发 hostapd.uc 写入, 包含 he_spr_non_srg_obss_pd_max_offset 激活 SR 控制字)
grep -q "set wireless.radio0.he_bss_color='42'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_bss_color"; exit 1; }
grep -q "set wireless.radio0.he_bss_color_enabled='1'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_bss_color_enabled (必要开关)"; exit 1; }
grep -q "set wireless.radio0.he_spr_psr_enabled='1'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_spr_psr_enabled"; exit 1; }
grep -q "set wireless.radio0.he_spr_non_srg_obss_pd_max_offset='20'" "$UCI_OUT" || { echo "FAIL: 缺少 radio0 he_spr_non_srg_obss_pd_max_offset"; exit 1; }

# 组播转单播真实键名: 必须是对齐 hostapd.sh / hostapd.uc 的 multicast_to_unicast_all
grep -q "set wireless.default_radio0.multicast_to_unicast_all='1'" "$UCI_OUT" || { echo "FAIL: 缺少 multicast_to_unicast_all='1'"; exit 1; }
! grep -q "set wireless.default_radio0.multicast_to_unicast='1'" "$UCI_OUT" || { echo "FAIL: 包含无效键名 multicast_to_unicast"; exit 1; }

# 2.4G 带宽策略: AX1800 Pro 2.4G 应锁定 HE20 避免 40MHz 频宽争抢丢包
grep -q "set wireless.radio1.htmode=\"HE20\"" "$UCI_OUT" || { echo "FAIL: AX1800 Pro 2.4G 应为 HE20"; exit 1; }

# 802.11k/v 漫游辅助链补全
grep -q "set wireless.default_radio0.rrm_neighbor_report='1'" "$UCI_OUT" || { echo "FAIL: 缺少 rrm_neighbor_report"; exit 1; }
grep -q "set wireless.default_radio0.rrm_beacon_report='1'" "$UCI_OUT" || { echo "FAIL: 缺少 rrm_beacon_report"; exit 1; }
grep -q "set wireless.default_radio0.wnm_sleep_mode='1'" "$UCI_OUT" || { echo "FAIL: 缺少 wnm_sleep_mode"; exit 1; }

# 确保移除了导致连接拒绝或 hostapd 语法报错的无效参数
! grep -q "ieee80211r='1'" "$UCI_OUT" || { echo "FAIL: 包含导致客户端拒绝连接的 ieee80211r"; exit 1; }
! grep -q "he_dlofdma='1'" "$UCI_OUT" || { echo "FAIL: 包含无效 UCI 选项 he_dlofdma"; exit 1; }
# qam256 不在 wireless.wifi-device.json schema 中, ath11k 也不消费该 UCI 键,
# 写入只会留下永不生效的死配置并误导排查.
! grep -q "qam256" "$UCI_OUT" || { echo "FAIL: 包含 schema 不存在的无效选项 qam256"; exit 1; }

# 2. 测试 AX6600 Athena (RE-CS-02 三频)
echo "jdcloud,re-cs-02" > "$TMP_DIR/tmp/sysinfo/board_name"
seed_radios none '' 0 1 2
> "$UCI_OUT"
bash "$TMP_DIR/test_run.sh"

echo "=== 检查 AX6600 Athena 三频输出 ==="
grep -q "set wireless.radio0.channel=\"149\"" "$UCI_OUT" || { echo "FAIL: Athena radio0 5.8G 应分配高频信道 (如 149)"; exit 1; }
grep -q "set wireless.radio0.htmode=\"HE80\"" "$UCI_OUT" || { echo "FAIL: Athena radio0 5.8G 应配置 HE80 (2x2 1201Mbps)"; exit 1; }
grep -q "set wireless.radio1.channel=\"1\"" "$UCI_OUT" || { echo "FAIL: Athena radio1 2.4G 应分配信道 1"; exit 1; }
grep -q "set wireless.radio1.htmode=\"HE20\"" "$UCI_OUT" || { echo "FAIL: Athena radio1 2.4G 应配置 HE20"; exit 1; }
grep -q "set wireless.radio2.channel=\"44\"" "$UCI_OUT" || { echo "FAIL: Athena radio2 5.2G 应分配低频信道 (如 44)"; exit 1; }
grep -q "set wireless.radio2.htmode=\"HE160\"" "$UCI_OUT" || { echo "FAIL: Athena radio2 5.2G 应开启 HE160 (4x4 4804Mbps)"; exit 1; }
# AX6600 radio2 QCN9074 4x4 规格
grep -q "set wireless.radio2.beamformer_antennas='4'" "$UCI_OUT" || { echo "FAIL: Athena radio2 应声明 beamformer_antennas=4"; exit 1; }
grep -q "set wireless.radio2.beamformee_antennas='4'" "$UCI_OUT" || { echo "FAIL: Athena radio2 应声明 beamformee_antennas=4"; exit 1; }

# 3. 测试 Wi-Fi 5 设备 (如歌华链 / R619AC: HT40/VHT80, 不应开启 Wi-Fi 6 专有特性)
echo "gehua,ghl-r-001" > "$TMP_DIR/tmp/sysinfo/board_name"
seed_radios none '' 0 1
> "$UCI_OUT"
bash "$TMP_DIR/test_run.sh"

echo "=== 检查 Wi-Fi 5 设备输出 (应跳过 ATF 及 HE 专有特性) ==="
! grep -q "airtime_mode" "$UCI_OUT" || { echo "FAIL: Wi-Fi 5 设备不应开启 airtime_mode 避免 hostapd 解析报错"; exit 1; }
! grep -q "airtime_bss_weight" "$UCI_OUT" || { echo "FAIL: Wi-Fi 5 设备不应开启 airtime_bss_weight"; exit 1; }
! grep -q "he_bss_color_enabled" "$UCI_OUT" || { echo "FAIL: Wi-Fi 5 设备不应配置 he_bss_color_enabled"; exit 1; }
! grep -q "he_su_beamformer" "$UCI_OUT" || { echo "FAIL: Wi-Fi 5 设备不应配置 he_su_beamformer"; exit 1; }
! grep -q "he_twt_required" "$UCI_OUT" || { echo "FAIL: Wi-Fi 5 设备不应配置 he_twt_required"; exit 1; }
grep -q "HT20" "$UCI_OUT" || { echo "FAIL: 歌华链 2.4G 应配置 HT20 根治断流"; exit 1; }
grep -q "VHT80" "$UCI_OUT" || { echo "FAIL: 歌华链 5G 应配置 VHT80"; exit 1; }


# 4. 首启时序 (报告第 1 条): radio 未生成时不得被消费, 生成后只应用一次
# 路由器为 busybox ash, 尽量用 POSIX shell 实跑; 可用 WIFI_TEST_SH 指定 (如 busybox ash 路径)
TEST_SH=bash
command -v dash >/dev/null 2>&1 && TEST_SH=dash
TEST_SH="${WIFI_TEST_SH:-$TEST_SH}"
echo "=== 检查首启时序 (使用 $TEST_SH 执行) ==="
echo "jdcloud,re-cs-02" > "$TMP_DIR/tmp/sysinfo/board_name"

# 4a. S10 时还没有任何 radio -> 必须 exit 1 (uci-defaults 保留脚本), 且不写任何配置
: > "$UCI_DB"; : > "$UCI_OUT"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
[ "$rc" -eq 1 ] || { echo "FAIL: 无 radio 时应 exit 1 让 uci-defaults 保留脚本, 实际 rc=$rc"; exit 1; }
[ ! -s "$UCI_OUT" ] || { echo "FAIL: 无 radio 时不应写入任何 uci 配置"; exit 1; }
[ ! -d "$CUSTOM_WIFI_LOCK" ] || { echo "FAIL: 退出后应释放互斥锁"; exit 1; }

# 4b. 只有 AHB 的 radio0/1, QCN9074 radio2 尚未出现 -> 仍需等待
seed_radios psk2+ccmp 12345678 0 1; : > "$UCI_OUT"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
[ "$rc" -eq 1 ] || { echo "FAIL: 雅典娜 radio2 未出现时应 exit 1, 实际 rc=$rc"; exit 1; }
[ ! -s "$UCI_OUT" ] || { echo "FAIL: radio 不全时不应写入部分配置"; exit 1; }

# 4c. 三个 radio 均为新上游出厂默认 (psk2+ccmp / 12345678) -> 应用定制并写完成标记
seed_radios psk2+ccmp 12345678 0 1 2; : > "$UCI_OUT"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
[ "$rc" -eq 0 ] || { echo "FAIL: radio 齐全时应 exit 0, 实际 rc=$rc"; exit 1; }
grep -q 'set wireless.radio2.htmode="HE160"' "$UCI_OUT" || { echo "FAIL: 上游默认 psk2+ccmp/12345678 应视为未改动并应用定制"; exit 1; }
grep -q "set wireless.default_radio0.ssid=\"JDC_AX6600_5G1\"" "$UCI_OUT" || { echo "FAIL: radio0 SSID 未应用"; exit 1; }
[ "$(uci -q get wireless.custom_wifi.done)" = "1" ] || { echo "FAIL: 应用后应写入 wireless.custom_wifi.done=1 完成标记"; exit 1; }

# 4d. 已有完成标记 -> 再次开机/hotplug 直接跳过, 不覆盖用户之后的改动
echo "wireless.default_radio0.ssid=UserSSID" >> "$UCI_DB"; : > "$UCI_OUT"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
[ "$rc" -eq 0 ] || { echo "FAIL: 已完成时应 exit 0, 实际 rc=$rc"; exit 1; }
[ ! -s "$UCI_OUT" ] || { echo "FAIL: 已有完成标记时不应再写任何配置"; exit 1; }
[ "$(uci -q get wireless.default_radio0.ssid)" = "UserSSID" ] || { echo "FAIL: 用户改动被覆盖"; exit 1; }

# 4e. 保留配置升级: 用户已改过密码的 radio 不覆盖, 其余仍为默认的 radio 照常应用
seed_radios psk2+ccmp 12345678 0 1 2
echo "wireless.default_radio0.key=my-own-pass" >> "$UCI_DB"; : > "$UCI_OUT"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
[ "$rc" -eq 0 ] || { echo "FAIL: rc=$rc"; exit 1; }
! grep -q "default_radio0\." "$UCI_OUT" || { echo "FAIL: 用户自定义密码的 radio0 不应被覆盖"; exit 1; }
grep -q "set wireless.default_radio1.ssid=" "$UCI_OUT" || { echo "FAIL: 仍为默认的 radio1 应被应用"; exit 1; }

# 4f. 另一实例持锁时不并发写入, exit 1 留待下次
seed_radios psk2+ccmp 12345678 0 1 2; : > "$UCI_OUT"
mkdir "$CUSTOM_WIFI_LOCK"
rc=0; "$TEST_SH" "$TMP_DIR/test_run.sh" || rc=$?
rmdir "$CUSTOM_WIFI_LOCK"
[ "$rc" -eq 1 ] && [ ! -s "$UCI_OUT" ] || { echo "FAIL: 锁被占用时应 exit 1 且不写配置, 实际 rc=$rc"; exit 1; }

# 4g. ieee80211 hotplug 补跑: radio 不全时保留脚本, 齐全后执行并删除
echo "=== 检查 ieee80211 hotplug 补跑 ==="
cp "$TMP_DIR/test_run.sh" "$TMP_DIR/992.sh"
seed_radios psk2+ccmp 12345678 0 1; : > "$UCI_OUT"
ACTION=add CUSTOM_WIFI_SCRIPT="$TMP_DIR/992.sh" "$TEST_SH" wrt_core/patches/99-custom-wifi-hotplug
[ -f "$TMP_DIR/992.sh" ] || { echo "FAIL: radio 不全时 hotplug 不应删除 992 脚本"; exit 1; }
seed_radios psk2+ccmp 12345678 0 1 2; : > "$UCI_OUT"
ACTION=remove CUSTOM_WIFI_SCRIPT="$TMP_DIR/992.sh" "$TEST_SH" wrt_core/patches/99-custom-wifi-hotplug
[ ! -s "$UCI_OUT" ] || { echo "FAIL: 非 add 事件不应执行"; exit 1; }
ACTION=add CUSTOM_WIFI_SCRIPT="$TMP_DIR/992.sh" "$TEST_SH" wrt_core/patches/99-custom-wifi-hotplug
[ ! -f "$TMP_DIR/992.sh" ] || { echo "FAIL: 应用成功后 hotplug 应删除 992 脚本"; exit 1; }
grep -q 'set wireless.radio2.channel="44"' "$UCI_OUT" || { echo "FAIL: hotplug 补跑未应用配置"; exit 1; }

# 4h. 注释如实说明 ch44 HE160 含 DFS
! grep -q "非 DFS" wrt_core/patches/992_set-wifi-uci.sh || { echo "FAIL: ch44 HE160 覆盖 52-64 DFS, 注释不应写'非 DFS'"; exit 1; }

echo "PASS: test_wifi_uci (全机型信道与兼容性测试通过)"
