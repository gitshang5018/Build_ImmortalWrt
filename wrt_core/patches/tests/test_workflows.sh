#!/usr/bin/env bash
set -e

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd)
cd "$REPO_ROOT"

fail() { echo "FAIL: $*" >&2; exit 1; }

WORKFLOW=.github/workflows/check-upstream.yml

echo "=== 上游更新必须可靠触发 Release WRT ==="
grep -Fq 'GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}' "$WORKFLOW" \
    || fail "触发步骤未通过 GH_TOKEN 环境变量传递 GitHub Token"
grep -Fq "gh api --method POST" "$WORKFLOW" \
    || fail "触发步骤未使用 gh api；HTTP 失败可能被旧 curl/echo 逻辑吞掉"
! grep -Fq 'Authorization: token ***' "$WORKFLOW" \
    || fail "Authorization 头仍包含损坏的 token 表达式"
! grep -A12 'name: 触发编译工作流' "$WORKFLOW" | grep -Fq '|| echo' \
    || fail "触发失败仍会被 || echo 转为成功"

echo "=== 上游检查必须跟踪各 ini 实际编译的 REPO_URL/REPO_BRANCH ==="
grep -Fq 'wrt_core/compilecfg/*.ini' "$WORKFLOW" \
    || fail "check-upstream 未按各机型 ini 的 REPO_URL/REPO_BRANCH 检查上游"
! grep -Fq 'git ls-remote https://github.com/immortalwrt/immortalwrt.git refs/heads/master' "$WORKFLOW" \
    || fail "check-upstream 仍写死检查 immortalwrt/immortalwrt master (jdcloud 实际用 VIKINGYFY/immortalwrt main)"
grep -Fxq 'REPO_URL=https://github.com/VIKINGYFY/immortalwrt.git' wrt_core/compilecfg/jdcloud_ipq60xx_immwrt.ini \
    || fail "jdcloud_ipq60xx 的上游来源已变化, 请同步核对 check-upstream"
# 有 PyYAML 时顺带校验 YAML 语法 (CI 镜像通常自带; 缺失时跳过, 不误报)
if command -v python3 >/dev/null && python3 -c "import yaml" 2>/dev/null; then
    for wf in .github/workflows/*.yml; do
        python3 -c "import sys, yaml; yaml.safe_load(open(sys.argv[1]))" "$wf" || fail "$wf 不是有效 YAML"
    done
fi

echo "=== 缓存必须按源码与机型隔离 ==="
BUILD_WRT=.github/workflows/build_wrt.yml
RELEASE_WRT=.github/workflows/release_wrt.yml

grep -Fq 'key: ${{ matrix.os }}-${{ inputs.model }}-${{ hashFiles(' "$BUILD_WRT" \
    || fail "Build WRT 主缓存键缺少机型，矩阵/重复构建会互相覆盖"
grep -Fq '${{ matrix.os }}-${{ inputs.model }}-${{ hashFiles(' "$BUILD_WRT" \
    || fail "Build WRT restore/cleanup 前缀缺少机型"
grep -Fq 'key: ubuntu-24.04-${{ matrix.model }}-${{ hashFiles(' "$RELEASE_WRT" \
    || fail "Release WRT 主缓存键缺少机型"
grep -Fq 'gh cache list --key ubuntu-24.04-${{ matrix.model }}-${{ hashFiles(' "$RELEASE_WRT" \
    || fail "Release WRT 清理步骤会跨机型删除缓存"

echo "=== 清理旧缓存必须在上传/发布成功之后 (失败时保留旧缓存) ==="
step_line() { grep -n -- "- name: $2\$" "$1" | head -n 1 | cut -d: -f1; }
for pair in "$BUILD_WRT:上传固件产物" "$RELEASE_WRT:发布固件至 Release"; do
    wf=${pair%%:*}; publish=${pair#*:}
    clean_at=$(step_line "$wf" "清理过期缓存"); publish_at=$(step_line "$wf" "$publish")
    [ -n "$clean_at" ] && [ -n "$publish_at" ] || fail "$wf 找不到缓存清理或发布步骤"
    [ "$clean_at" -gt "$publish_at" ] || fail "$wf 在发布/上传之前就删除旧缓存, 后续失败会丢失缓存"
done

echo "=== 无固件产物时上传必须失败 ==="
grep -Fq 'if-no-files-found: error' "$BUILD_WRT" \
    || fail "Build WRT 在固件目录为空时仍可能报告上传成功"

echo "=== 快速回归测试必须在独立 CI 与固件构建前执行 ==="
for workflow in .github/workflows/test_wrt.yml "$BUILD_WRT" "$RELEASE_WRT"; do
    grep -Fq 'bash wrt_core/patches/tests/run_core.sh' "$workflow" \
        || fail "$workflow 未运行统一核心回归测试"
done

echo "PASS: test_workflows"
