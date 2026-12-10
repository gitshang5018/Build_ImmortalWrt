#!/usr/bin/env bash
set -e

PKG_DIR="package/services/aerowrt"

echo "=== 1. 检查 aerowrt 包结构完整性 ==="
[ -f "$PKG_DIR/Makefile" ] || { echo "FAIL: Makefile 不存在"; exit 1; }
grep -q "PKG_BUILD_FLAGS:=no-mips16" "$PKG_DIR/Makefile" || { echo "FAIL: Makefile 缺少 no-mips16 设置"; exit 1; }
grep -q "CGO_ENABLED=0" "$PKG_DIR/Makefile" || { echo "FAIL: Makefile 缺少 CGO_ENABLED=0 设置"; exit 1; }
grep -q "GO_PKG_DEFAULT_LDFLAGS" "$PKG_DIR/Makefile" || { echo "FAIL: Makefile 缺少 GO_PKG_DEFAULT_LDFLAGS 设置"; exit 1; }
[ -f "$PKG_DIR/files/aerowrt.init" ] || { echo "FAIL: aerowrt.init 缺失"; exit 1; }
[ -f "$PKG_DIR/files/aerowrt.config" ] || { echo "FAIL: aerowrt.config 缺失"; exit 1; }
[ -f "$PKG_DIR/src/main.go" ] || { echo "FAIL: main.go 缺失"; exit 1; }
[ -f "$PKG_DIR/src/web/dist/index.html" ] || { echo "FAIL: WebUI index.html 缺失"; exit 1; }
[ -f "$PKG_DIR/src/web/dist/login.html" ] || { echo "FAIL: WebUI login.html 缺失"; exit 1; }
# 新版 WebUI 是单文件构建 (React + vite-plugin-singlefile): JS/CSS 全部内联进 index.html,
# 旧的 app.js/app.css 已删除; 若 index.html 引用了 dist/assets/ 下的文件, Go embed 不内嵌子目录,
# 打包后会 404, 故此处直接拦截。
! grep -q "/assets/" "$PKG_DIR/src/web/dist/index.html" || { echo "FAIL: WebUI index.html 引用了外部 asset (单文件构建失效)"; exit 1; }
grep -q 'id="root"' "$PKG_DIR/src/web/dist/index.html" || { echo "FAIL: WebUI index.html 缺少 React 挂载点"; exit 1; }
[ -f "$PKG_DIR/files/luci/menu.d/luci-app-aerowrt.json" ] || { echo "FAIL: LuCI menu.d 缺失"; exit 1; }
[ -f "$PKG_DIR/files/luci/acl.d/luci-app-aerowrt.json" ] || { echo "FAIL: LuCI acl.d 缺失"; exit 1; }
[ -f "$PKG_DIR/files/luci/view/overview.js" ] || { echo "FAIL: LuCI view 缺失"; exit 1; }
[ ! -e "$PKG_DIR/files/luci/controller/aerowrt.lua" ] || { echo "FAIL: 不应再安装 Lua controller (与 menu.d 重复)"; exit 1; }
! grep -q "firewall.aerowrt_wan=rule" "$PKG_DIR/files/aerowrt.init" || { echo "FAIL: 控制台不得对 WAN 开放"; exit 1; }
! grep -q "ENABLE_DEPRECATED" "$PKG_DIR/files/aerowrt.init" || { echo "FAIL: 不应依赖 sing-box 已移除的 deprecated 开关"; exit 1; }

echo "=== 2. 运行 Go 自动化单元测试 ==="
pushd "$PKG_DIR/src" >/dev/null
go test ./... -v
popd >/dev/null

echo "=== 3. 验证跨平台交叉编译能力 (x86_64, aarch64, mipsle) ==="
pushd "$PKG_DIR/src" >/dev/null
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /tmp/aerowrt-amd64 main.go
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o /tmp/aerowrt-arm64 main.go
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -ldflags="-s -w" -o /tmp/aerowrt-mipsle main.go
rm -f /tmp/aerowrt-amd64 /tmp/aerowrt-arm64 /tmp/aerowrt-mipsle
popd >/dev/null

echo "PASS: test_aerowrt (结构完整性、Go 单元测试与多架构交叉编译全链路通过)"
