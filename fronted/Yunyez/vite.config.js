import { defineConfig, loadEnv } from 'vite'
import path from 'path'
import vue from '@vitejs/plugin-vue'

import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import viteImagemin from 'vite-plugin-imagemin'

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // 从 .env/ 目录加载环境变量（根据 --mode 自动匹配 .env.[mode] 文件）
  const env = loadEnv(mode, './.env', '')
  const baseURL = env.VITE_API_BASE_URL

  return {
    plugins: [vue(),
    // 图片压缩 + 自动转 WebP
    viteImagemin({
      webp: {
        quality: 80 // 图片质量 80%
      }
    }),
    AutoImport({
      resolvers: [ElementPlusResolver()],
    }),
    Components({
      resolvers: [ElementPlusResolver()],
    }),
    ],
    // 指定 .env 文件所在目录
    envDir: './.env',
    resolve: {
      alias: {
        '@': path.resolve(__dirname, './src')
      }
    },
    // CORS 配置：开发环境通过代理转发 /api 请求
    server: {
      proxy: {
        '/api': {
          target: baseURL,
          changeOrigin: true,
        },
      },
    },
  }
})
