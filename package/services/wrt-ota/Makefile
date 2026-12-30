include $(TOPDIR)/rules.mk

PKG_NAME:=wrt-ota
PKG_VERSION:=1.0.0
PKG_RELEASE:=1
PKG_LICENSE:=MIT
PKG_MAINTAINER:=Build_ImmortalWrt

include $(INCLUDE_DIR)/package.mk

define Package/wrt-ota
  SECTION:=utils
  CATEGORY:=Utilities
  TITLE:=Online firmware update via GitHub Release (with gh proxy)
  DEPENDS:=+ca-bundle +wget-ssl
endef

define Package/wrt-ota/description
  Check GitHub Releases for a newer firmware of this model, download it
  through GitHub proxy mirrors, verify sha256 and sysupgrade.
  LuCI page under System > Online Update.
endef

define Build/Compile
endef

define Package/wrt-ota/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) ./files/wrt-update $(1)/usr/bin/wrt-update
	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/wrt-ota.config $(1)/etc/config/wrt-ota
	$(INSTALL_DIR) $(1)/usr/share/luci/menu.d
	$(INSTALL_DATA) ./files/luci/menu.d/* $(1)/usr/share/luci/menu.d/
	$(INSTALL_DIR) $(1)/usr/share/rpcd/acl.d
	$(INSTALL_DATA) ./files/luci/acl.d/* $(1)/usr/share/rpcd/acl.d/
	$(INSTALL_DIR) $(1)/www/luci-static/resources/view/wrt-ota
	$(INSTALL_DATA) ./files/luci/view/update.js $(1)/www/luci-static/resources/view/wrt-ota/update.js
endef

$(eval $(call BuildPackage,wrt-ota))
