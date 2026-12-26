import { defineConfig } from 'vitest/config'

// `npm run dev` has its own name and icon, so both can be on one Home Screen.
export default defineConfig(({ command }) => ({
  publicDir: command === 'serve' ? 'public-dev' : 'public',
  plugins: [
    {
      name: 'dev-name',
      apply: 'serve',
      transformIndexHtml: (html) => html.replaceAll('GoMii', 'GoMii Dev'),
    },
  ],
  build: {
    assetsInlineLimit: 0, // the Content-Security-Policy allows no data: URLs
  },
  test: { css: true }, // theme.test.ts reads theme.css
  server: {
    host: '0.0.0.0',
    // `npm run dev` with a GoMii that has no certificate. The Host header stays
    // as it is, so GoMii's own checks also work here. Vite changes it by default.
    proxy: { '/api': { target: 'http://127.0.0.1:8443', changeOrigin: false } },
  },
}))
