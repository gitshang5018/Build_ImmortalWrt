#
# OpenWrt package Makefile for aerowrt
#

include $(TOPDIR)/rules.mk

PKG_NAME:=aerowrt
PKG_VERSION:=1.1.0
PKG_RELEASE:=4

PKG_LICENSE:=MIT
PKG_MAINTAINER:=AeroWrt Developers

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16
PKG_USE_MIPS16:=0

TARGET_CFLAGS += -mno-mips16
TARGET_CXXFLAGS += -mno-mips16

GO_PKG:=aerowrt
GO_PKG_LDFLAGS:=-s -w

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

# 强制禁用 CGO 并去除 MIPS16，解决 MIPS (mipsel_24kc) 架构下 cgo 汇编与 musl 编译冲突
GO_PKG_TARGET_VARS:=$(filter-out CGO_ENABLED=%,$(GO_PKG_TARGET_VARS)) CGO_ENABLED=0
GO_PKG_VARS:=$(filter-out CGO_ENABLED=%,$(GO_PKG_VARS)) CGO_ENABLED=0
MAKE_VARS += CGO_ENABLED=0

# 纯 Go 静态构建：覆盖 golang-package.mk 默认注入的 -linkmode external (需 cgo 依赖，无 CGO 时会导致链接报错)
GO_PKG_DEFAULT_LDFLAGS:=-s -w

define Package/aerowrt
  SECTION:=net
  CATEGORY:=Network
  SUBMENU:=Web Servers/Proxies
  TITLE:=AeroWrt Modern Transparent Proxy Suite for OpenWrt
  URL:=https://github.com/gitshang5018/Build_ImmortalWrt
  DEPENDS:=$(GO_ARCH_DEPENDS) +sing-box +kmod-tun +ca-bundle +mosdns +xray-core
endef

define Package/aerowrt/description
  A modern, lightweight, standalone WebUI transparent proxy suite for OpenWrt,
  with Sing-box core, strategy groups, chain proxying, and seamless MosDNS integration.
endef

define Package/aerowrt/install
	$(call GoPackage/Package/Install/Bin,$(PKG_INSTALL_DIR))

	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_INSTALL_DIR)/usr/bin/aerowrt $(1)/usr/bin/aerowrt

	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/aerowrt.init $(1)/etc/init.d/aerowrt

	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/aerowrt.config $(1)/etc/config/aerowrt

	$(INSTALL_DIR) $(1)/etc/aerowrt
	$(INSTALL_DATA) ./files/mosdns/aerowrt.yaml $(1)/etc/aerowrt/mosdns.yaml

	$(INSTALL_DIR) $(1)/lib/upgrade/keep.d
	$(INSTALL_DATA) ./files/keep.d/aerowrt $(1)/lib/upgrade/keep.d/aerowrt

	$(INSTALL_DIR) $(1)/www/aerowrt
	$(INSTALL_DATA) ./src/web/dist/* $(1)/www/aerowrt/

	$(INSTALL_DIR) $(1)/usr/share/luci/menu.d
	$(INSTALL_DATA) ./files/luci/menu.d/* $(1)/usr/share/luci/menu.d/

	$(INSTALL_DIR) $(1)/usr/share/rpcd/acl.d
	$(INSTALL_DATA) ./files/luci/acl.d/* $(1)/usr/share/rpcd/acl.d/

	$(INSTALL_DIR) $(1)/www/luci-static/resources/view/aerowrt
	$(INSTALL_DATA) ./files/luci/view/overview.js $(1)/www/luci-static/resources/view/aerowrt/overview.js
endef

define Package/aerowrt/postinst
#!/bin/sh
# 旧版 WebUI 是多文件 (index.html + app.js + app.css); 新版是单文件 index.html。
# 升级后残留的旧 app.js/app.css 虽不再被引用, 仍清理掉, 避免与新版混淆。
rm -f /www/aerowrt/app.js /www/aerowrt/app.css
exit 0
endef

$(eval $(call GoPackage/GoSubMenuAnnotation,aerowrt))
$(eval $(call BuildPackage,aerowrt))
