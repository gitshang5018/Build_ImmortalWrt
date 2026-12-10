import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { viteSingleFile } from 'vite-plugin-singlefile';

// AeroWrt 控制中心：构建为单文件 dist/index.html（JS/CSS 全部内联）。
// 原因：Go 以 //go:embed dist/* 内嵌（* 不含子目录，dist/assets/ 不会被内嵌），
// 且 IPK 安装到路由器 /www/aerowrt/ 后由 FileServer 直出；单文件在两种路径下都能工作，
// 无需改 embed.go 与 build_aerowrt.yml。
export default defineConfig({
  plugins: [react(), viteSingleFile()],
  build: {
    outDir: '../dist',
    emptyOutDir: false,
    assetsInlineLimit: 100000000,
    chunkSizeWarningLimit: 2000,
  },
});
