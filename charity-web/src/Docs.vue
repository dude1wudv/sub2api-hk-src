<template>
  <div class="kc-docs-shell">
    <DocsLayout
      :pages="pages"
      locale="zh"
      :site-name="overview?.site_title || 'XJTU Free AI'"
      home-href="/"
      console-href="/#groups"
      console-label="领取专属 Key"
      models-href="/docs?page=models"
      :legacy-sections="legacySections"
      :dark="theme === 'dark'"
      @toggle-theme="toggleTheme"
    >
      <template #brand-mark>
        <span class="brand-mark docs-brand-mark" aria-hidden="true">
          <span class="brand-mark-disc" />
          <span class="brand-mark-square" />
        </span>
      </template>
      <template #section-extra="{ section }">
        <template v-if="section.id === 'models'">
          <div
            v-if="hasModels"
            class="price-table-wrap"
            role="region"
            aria-label="各公益分组的模型价格"
            tabindex="0"
          >
            <table class="price-table">
              <caption>每百万 token 的折前价格</caption>
              <thead>
                <tr>
                  <th scope="col">分组</th>
                  <th scope="col">模型</th>
                  <th scope="col">输入</th>
                  <th scope="col">输出</th>
                  <th scope="col">缓存读取</th>
                </tr>
              </thead>
              <tbody>
                <template v-for="group in overview?.groups" :key="group.id">
                  <tr v-for="model in group.models" :key="`${group.id}:${model.name}`">
                    <td>{{ group.name }}</td>
                    <td><code>{{ model.name }}</code></td>
                    <td class="tabular">{{ formatPricePerMillion(model.input_price_per_million, model.price_currency) }}</td>
                    <td class="tabular">{{ formatPricePerMillion(model.output_price_per_million, model.price_currency) }}</td>
                    <td class="tabular">{{ formatPricePerMillion(model.cache_read_per_million, model.price_currency) }}</td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
          <p v-else class="price-status" role="status">
            {{ overviewError ? '模型价格暂时无法加载。' : overview ? '暂无可显示的模型。' : '正在加载模型与价格…' }}
            <a v-if="overviewError || overview" href="/#groups">查看分组实时状态</a>
          </p>
        </template>
      </template>
    </DocsLayout>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import DocsLayout from '@docs/DocsLayout.vue'
import { fetchCharityOverview, type CharityPublicOverview } from './api'
import { createCharityDocs, legacySections } from './charityDocs'
import { formatPricePerMillion } from './utils'
import { useCharityTheme } from './useCharityTheme'

const pages = createCharityDocs(window.location.origin)
const { theme, toggleTheme } = useCharityTheme()
const overview = ref<CharityPublicOverview>()
const overviewError = ref(false)
const hasModels = computed(() => overview.value?.groups.some((group) => group.models.length) ?? false)

onMounted(async () => {
  try {
    overview.value = await fetchCharityOverview()
  } catch {
    overviewError.value = true
  }
})
</script>

<style scoped>
.docs-brand-mark {
  width: 30px;
  height: 30px;
}

.kc-docs-shell :deep(.api-docs) {
  --docs-paper: #efe9dc;
  --docs-surface: #efe9dc;
  --docs-ink: #17130e;
  --docs-text: #17130e;
  --docs-muted: #1c4a87;
  --docs-border: #17130e;
  --docs-active: #f4b301;
  --docs-link: #1c4a87;
  --docs-code: #17130e;
  --docs-code-bar: #17130e;
  --docs-code-border: #17130e;
  font-family: var(--font-sans);
  font-weight: 700;
}

.kc-docs-shell :deep(.api-docs.docs-dark) {
  --docs-paper: #17130e;
  --docs-surface: #17130e;
  --docs-ink: #efe9dc;
  --docs-text: #efe9dc;
  --docs-muted: #f4b301;
  --docs-border: #efe9dc;
  --docs-active: #1c4a87;
  --docs-link: #f4b301;
  --docs-code: #17130e;
  --docs-code-bar: #1c4a87;
  --docs-code-border: #efe9dc;
}

.kc-docs-shell :deep(.docs-bar),
.kc-docs-shell :deep(.docs-tabs) {
  border-bottom: 2px solid var(--docs-border);
}

.kc-docs-shell :deep(.docs-sidebar) {
  border-right: 2px solid var(--docs-border);
}

.kc-docs-shell :deep(.docs-article-header) {
  border-bottom: 3px solid var(--docs-border);
}

.kc-docs-shell :deep(.docs-article-header h1) {
  font-weight: 900;
  letter-spacing: -0.03em;
  line-height: 1;
}

.kc-docs-shell :deep(.docs-section h2) {
  font-weight: 900;
  letter-spacing: -0.02em;
}

.kc-docs-shell :deep(.docs-icon-button),
.kc-docs-shell :deep(.docs-search-trigger),
.kc-docs-shell :deep(.docs-search-trigger kbd),
.kc-docs-shell :deep(.docs-filter input),
.kc-docs-shell :deep(.docs-group),
.kc-docs-shell :deep(.docs-sidebar a),
.kc-docs-shell :deep(.docs-reading),
.kc-docs-shell :deep(.docs-callout),
.kc-docs-shell :deep(.docs-table),
.kc-docs-shell :deep(.docs-table code),
.kc-docs-shell :deep(.docs-endpoint),
.kc-docs-shell :deep(.docs-method),
.kc-docs-shell :deep(.docs-auth),
.kc-docs-shell :deep(.docs-actions a),
.kc-docs-shell :deep(.docs-section-action),
.kc-docs-shell :deep(.docs-section-action a),
.kc-docs-shell :deep(.docs-cards a),
.kc-docs-shell :deep(.docs-pagination a),
.kc-docs-shell :deep(.docs-dialog),
.kc-docs-shell :deep(.docs-results a),
.kc-docs-shell :deep(.docs-mobile-toc),
.kc-docs-shell :deep(.docs-code),
.kc-docs-shell :deep(.docs-code-tools button) {
  border-radius: 0;
  box-shadow: none;
}

.kc-docs-shell :deep(.docs-search-trigger),
.kc-docs-shell :deep(.docs-filter input),
.kc-docs-shell :deep(.docs-table),
.kc-docs-shell :deep(.docs-endpoint),
.kc-docs-shell :deep(.docs-actions a),
.kc-docs-shell :deep(.docs-section-action),
.kc-docs-shell :deep(.docs-section-action a),
.kc-docs-shell :deep(.docs-cards a),
.kc-docs-shell :deep(.docs-pagination a),
.kc-docs-shell :deep(.docs-dialog),
.kc-docs-shell :deep(.docs-code) {
  border-width: 2px;
}

.kc-docs-shell :deep(.docs-actions .docs-primary),
.kc-docs-shell :deep(.docs-section-action .docs-primary) {
  background: #e0231b;
  border-color: #e0231b;
  color: #efe9dc;
  font-weight: 900;
  letter-spacing: 0.06em;
}

.kc-docs-shell :deep(.docs-actions .docs-primary:hover),
.kc-docs-shell :deep(.docs-section-action .docs-primary:hover) {
  background: #1c4a87;
  border-color: #1c4a87;
  text-decoration: none;
}

.kc-docs-shell :deep(.docs-callout) {
  border: 2px solid var(--docs-border);
  border-left: 6px solid #1c4a87;
  background: var(--docs-paper);
}

.kc-docs-shell :deep(.docs-callout[data-tone='tip']) {
  --docs-link: #1c4a87;
  border-left-color: #1c4a87;
}

.kc-docs-shell :deep(.docs-callout[data-tone='warning']) {
  --docs-link: #17130e;
  border-left-color: #f4b301;
}

.kc-docs-shell :deep(.docs-dark .docs-callout[data-tone='warning']) {
  --docs-link: #f4b301;
}

.kc-docs-shell :deep(.docs-callout[data-tone='danger']) {
  --docs-link: #e0231b;
  border-left-color: #e0231b;
}

.kc-docs-shell :deep(.docs-table th) {
  background: #17130e;
  color: #efe9dc;
  font-weight: 900;
  letter-spacing: 0.06em;
}

.kc-docs-shell :deep(.docs-dark .docs-table th) {
  background: #efe9dc;
  color: #17130e;
}

.kc-docs-shell :deep(.docs-code) {
  border-top: 6px solid #f4b301;
}

.kc-docs-shell :deep(.docs-code-header) {
  border-bottom: 2px solid #efe9dc;
  color: #efe9dc;
}

.kc-docs-shell :deep(.docs-code-languages),
.kc-docs-shell :deep(.docs-code-tools),
.kc-docs-shell :deep(.docs-code-label) {
  color: #efe9dc;
}

.kc-docs-shell :deep(.docs-code-languages button[aria-pressed='true']) {
  border-bottom-color: #f4b301;
  color: #f4b301;
}

.kc-docs-shell :deep(.docs-code pre) {
  color: #efe9dc;
}

.kc-docs-shell :deep([data-token='keyword']),
.kc-docs-shell :deep([data-token='flag']) {
  color: #f4b301;
}

.kc-docs-shell :deep([data-token='string']),
.kc-docs-shell :deep([data-token='key']),
.kc-docs-shell :deep([data-token='url']) {
  color: #efe9dc;
}

.kc-docs-shell :deep([data-token='number']),
.kc-docs-shell :deep([data-token='var']) {
  color: #e0231b;
}

.kc-docs-shell :deep([data-token='comment']) {
  color: #efe9dc;
}

.kc-docs-shell :deep(.docs-step) {
  border-radius: 999px;
  background: #e0231b;
  border: 0;
  color: #efe9dc;
  font-weight: 900;
}

.kc-docs-shell :deep(.docs-reading) {
  border: 2px solid var(--docs-border);
  background: #f4b301;
  color: #17130e;
  font-weight: 900;
}

.kc-docs-shell :deep(.docs-tabs a[aria-current]) {
  border-bottom: 4px solid #e0231b;
}

.price-table-wrap {
  max-width: 100%;
  margin: 24px 0;
  overflow-x: auto;
  border: 2px solid var(--ink);
  border-radius: 0;
  background: var(--bg);
}

.price-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.price-table caption {
  padding: 12px 16px;
  text-align: left;
  font-weight: 900;
  letter-spacing: 0.08em;
  background: var(--color-chrome-yellow);
  color: var(--color-warm-ink);
  border-bottom: 2px solid var(--ink);
}

.price-table th,
.price-table td {
  padding: 12px 16px;
  border-bottom: 1px solid var(--ink);
  text-align: left;
  white-space: nowrap;
}

.price-table th {
  background: var(--ink);
  color: var(--bg);
  font-weight: 900;
  letter-spacing: 0.06em;
}

.price-table tbody tr:last-child td {
  border-bottom: 0;
}

.price-status {
  margin: 16px 0;
  color: var(--ink);
  font-weight: 700;
}

.price-status a {
  color: var(--link);
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
