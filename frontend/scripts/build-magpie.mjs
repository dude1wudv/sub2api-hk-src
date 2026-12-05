import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'

const require = createRequire(import.meta.url)
const plugin = new URL('../../integrations/magpie-sub2api/', import.meta.url)
const license = await readFile(new URL('LICENSE.upstream', plugin), 'utf8')

await build({
  configFile: false,
  publicDir: false,
  define: { __HK_MAGPIE_SITE_URL__: JSON.stringify('https://patrickapi.microedulab.com') },
  resolve: { alias: { 'magpie-sub2api': require.resolve('magpie-sub2api') } },
  build: {
    target: 'node20',
    outDir: fileURLToPath(new URL('../../backend/internal/web/dist/assets/', import.meta.url)),
    emptyOutDir: false,
    minify: false,
    sourcemap: false,
    lib: {
      entry: fileURLToPath(new URL('standalone.mjs', plugin)),
      formats: ['es'],
      fileName: () => 'magpie-sub2api-hk.mjs',
    },
    rollupOptions: {
      external: /^node:/,
      output: { banner: `/*! Upstream magpie-sub2api MIT license\n${license.trim()}\n*/` },
    },
  },
})
