import fs from 'node:fs'
import dns from 'node:dns'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const __filename = fileURLToPath(import.meta.url)
const configRoot = path.dirname(__filename)
const runtimeRoot = process.cwd()
const projectRoot = fs.existsSync(path.resolve(runtimeRoot, 'src')) ? runtimeRoot : configRoot

dns.setDefaultResultOrder('ipv4first')

export default defineConfig(({ command }) => ({
  root: projectRoot,
  base: '/',
  plugins: [react()],
  resolve: {
    preserveSymlinks: true,
    alias: {
      '@': path.resolve(projectRoot, './src'),
    },
  },
  server: {
    port: 5180,
    host: '0.0.0.0',
    fs: {
      allow: [projectRoot, configRoot],
    },
    proxy: {
      '/admin': {
        target: 'http://localhost:8081',
        changeOrigin: true,
      },
    },
  },
}))
