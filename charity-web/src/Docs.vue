<template>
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
    <template #brand-mark><span class="brand-mark docs-brand-mark" aria-hidden="true">AI</span></template>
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
                <tr v-for="model in group.models" :key="model.name">
                  <td>{{ group.name }}</td>
                  <td><code>{{ model.name }}</code></td>
                  <td>{{ formatPricePerMillion(model.input_price_per_million, model.price_currency) }}</td>
                  <td>{{ formatPricePerMillion(model.output_price_per_million, model.price_currency) }}</td>
                  <td>{{ formatPricePerMillion(model.cache_read_per_million, model.price_currency) }}</td>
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
  width: 28px;
  height: 28px;
  border-radius: 7px;
  font-size: 12px;
}

.price-table-wrap {
  max-width: 100%;
  margin: 16px 0;
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
}

.price-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.price-table caption {
  padding: 10px 12px;
  text-align: left;
  color: var(--text-muted);
}

.price-table th,
.price-table td {
  padding: 10px 12px;
  border-bottom: 1px solid var(--border);
  text-align: left;
  white-space: nowrap;
}

.price-table th {
  color: var(--text-muted);
  font-weight: 600;
}

.price-table tbody tr:last-child td {
  border-bottom: 0;
}

.price-status {
  margin: 16px 0;
  color: var(--text-muted);
}

.price-status a {
  color: var(--accent-text);
}
</style>
