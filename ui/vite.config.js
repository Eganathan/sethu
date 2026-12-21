import { defineConfig } from 'vite'

// Built files are served by Sethu under /ui/. Fonts stay as files: the
// content security policy allows only this server, not data: addresses.
export default defineConfig({
  base: '/ui/',
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://127.0.0.1:38400' } },
})
