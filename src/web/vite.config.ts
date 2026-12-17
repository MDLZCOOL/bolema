import { defineConfig, type ProxyOptions } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { viteSingleFile } from 'vite-plugin-singlefile'

const target = 'http://127.0.0.1:17321'
const proxy: ProxyOptions = {
  target,
  changeOrigin: true,
  configure(server) {
    server.on('proxyReq', (out, req) => {
      if (req.headers.origin === 'http://127.0.0.1:5173') {
        out.setHeader('Origin', target)
      }
    })
  },
}

export default defineConfig({
  base: './',
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy: { '/api': proxy, '/media': proxy },
  },
  plugins: [react(), tailwindcss(), viteSingleFile()],
  build: { target: 'es2022' },
})
