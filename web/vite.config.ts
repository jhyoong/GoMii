import { defineConfig } from 'vitest/config'

export default defineConfig({
  build: {
    assetsInlineLimit: 0, // the Content-Security-Policy allows no data: URLs
  },
  test: { css: true }, // theme.test.ts reads theme.css
  server: {
    host: '0.0.0.0',
    // `npm run dev` with a GoMii that has no certificate. The Host header stays
    // as it is, so GoMii's own checks also work here.
    proxy: { '/api': 'http://127.0.0.1:8443' },
  },
})
