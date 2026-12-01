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

echo "=== 无固件产物时上传必须失败 ==="
grep -Fq 'if-no-files-found: error' "$BUILD_WRT" \
    || fail "Build WRT 在固件目录为空时仍可能报告上传成功"

echo "=== 快速回归测试必须在独立 CI 与固件构建前执行 ==="
for workflow in .github/workflows/test_wrt.yml "$BUILD_WRT" "$RELEASE_WRT"; do
    grep -Fq 'bash wrt_core/patches/tests/run_core.sh' "$workflow" \
        || fail "$workflow 未运行统一核心回归测试"
done

echo "PASS: test_workflows"
