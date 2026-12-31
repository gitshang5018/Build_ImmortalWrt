#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd)
cd "$REPO_ROOT"

# 仅包含无需完整 OpenWrt 源码树、Go 或 Android SDK 的快速测试。
# AeroWrt 与 Android 的构建/测试由各自专用 workflow 负责。
tests=(
    test_custom_settings.sh
    test_smp_affinity.sh
    test_golang_version.sh
    test_wifi_uci.sh
    test_theme_athena.sh
    test_docker_binary_daemon.sh
    test_config_profiles.sh
    test_artifacts.sh
    test_workflows.sh
    test_wrt_ota.sh
    test_ath11k_patches.sh
)

for test_file in "${tests[@]}"; do
    test_path="$SCRIPT_DIR/$test_file"
    bash -n "$test_path"
    echo "===== $test_file ====="
    bash "$test_path"
done

echo "PASS: ${#tests[@]} core firmware regression suites"
