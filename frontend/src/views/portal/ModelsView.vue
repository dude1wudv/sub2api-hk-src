<script lang="ts">
import type { ModelPlazaResponse } from '@/api/modelPlaza'
import type { CatalogueFilters } from '@/components/modelPlaza/catalogue'

// One in-memory slot. Never persist personalized prices or keep a list of past users.
interface CatalogueSession {
  owner: number | 'guest'
  response: ModelPlazaResponse
  expires: number
  filters?: CatalogueFilters
  modelQuery?: string
}
let recent: CatalogueSession | undefined
</script>

<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PatrickBrand from '@/components/brand/PatrickBrand.vue'
import { UiButton, UiTabs, type UnderlineTab } from '@/ui'
import { getModelPlaza } from '@/api/modelPlaza'
import { useAuthStore, useAppStore } from '@/stores'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { useColorMode } from '@/composables/useColorMode'
import ModelPlazaContent from '@/components/modelPlaza/ModelPlazaContent.vue'
import ModelCostCalculator from '@/components/portal/ModelCostCalculator.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'

const AvailableChannelsView = defineAsyncComponent(() => import('@/views/user/AvailableChannelsView.vue'))
const ChatModelsView = defineAsyncComponent(() => import('@/views/portal/ChatModelsView.vue'))

const route = useRoute()
const auth = useAuthStore()
const app = useAppStore()
const { locale } = useI18n()
const { isDark, toggleMode } = useColorMode()
const text = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)

const embedded = computed(() => route.query.embedded === '1' && auth.isAuthenticated)
const enabled = computed(() => resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.modelPlaza))
const channelsEnabled = computed(() => auth.isAuthenticated && resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.availableChannels))

const data = shallowRef<ModelPlazaResponse | null>(null)
const owner = computed<number | 'guest'>(() => auth.isAuthenticated ? auth.user?.id ?? 'guest' : 'guest')
const session = shallowRef<CatalogueSession>()
function saveFilters(filters: CatalogueFilters) {
  if (!session.value) return
  session.value.modelQuery = modelQuery.value
  session.value.filters = filters
}
const loading = ref(false)
const error = ref('')
const modelQuery = computed(() => typeof route.query.model === 'string' ? route.query.model : undefined)
const activeTab = ref(
  route.query.tab === 'channels' && channelsEnabled.value
    ? 'channels'
    : route.query.tab === 'chat' && auth.isAuthenticated
      ? 'chat'
      : 'catalog'
)

const estimatorOpen = ref(route.query.tab === 'calculator')
const comparedKeys = ref<string[]>([])

const tabs = computed<UnderlineTab[]>(() => {
  const list: UnderlineTab[] = [
    { value: 'catalog', label: text('定价目录', 'Pricing catalog') }
  ]
  if (auth.isAuthenticated) {
    list.push({ value: 'chat', label: text('对话模型', 'Chat models') })
  }
  if (channelsEnabled.value) {
    list.push({ value: 'channels', label: text('可用渠道与倍率', 'Available channels') })
  }
  return list
})

function toggleCompare(key: string) {
  if (comparedKeys.value.includes(key)) {
    comparedKeys.value = comparedKeys.value.filter((k) => k !== key)
  } else {
    comparedKeys.value = [...comparedKeys.value, key]
    estimatorOpen.value = true
  }
}

function addCompare(key: string) {
  if (!comparedKeys.value.includes(key)) {
    comparedKeys.value = [...comparedKeys.value, key]
  }
}

function removeCompare(key: string) {
  comparedKeys.value = comparedKeys.value.filter((k) => k !== key)
}

function clearCompare() {
  comparedKeys.value = []
}

// The API client reads storage at request time. An overlapping sign-in in a
// second tab must not associate its response with this tab's account.
function matchesSession() {
  const token = localStorage.getItem('auth_token')
  if (!token) return owner.value === 'guest' && !auth.token
  return owner.value != null && owner.value !== 'guest' &&
    JSON.parse(localStorage.getItem('auth_user') ?? 'null')?.id === owner.value
}

let request: AbortController | undefined
async function load(refresh = false) {
  request?.abort()
  const current = new AbortController()
  request = current
  const id = owner.value
  if (recent?.owner !== id || id == null) recent = undefined
  session.value = recent
  data.value = null
  loading.value = true
  error.value = ''
  try {
    if (!app.publicSettingsLoaded) await app.fetchPublicSettings()
    if (current.signal.aborted || !enabled.value) return
    if (!matchesSession()) throw new Error('Session changed')
    if (!refresh && recent && recent.expires > Date.now()) {
      data.value = recent.response
      return
    }
    const result = await getModelPlaza({ signal: current.signal })
    if (current.signal.aborted || id !== owner.value) return
    if (!matchesSession()) throw new Error('Session changed')
    data.value = result
    recent = { owner: id, response: result, expires: Date.now() + 60_000, filters: session.value?.filters, modelQuery: session.value?.modelQuery }
    session.value = recent
  } catch {
    if (!current.signal.aborted) error.value = text('模型价格加载失败，请重试。', 'Could not load model pricing. Please retry.')
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

watch(() => route.query.tab, (value) => {
  if (value === 'calculator') estimatorOpen.value = true
  else if (value === 'channels' && channelsEnabled.value) activeTab.value = 'channels'
  else if (value === 'chat' && auth.isAuthenticated) activeTab.value = 'chat'
})
watch(owner, (_, previous) => {
  if (previous !== undefined) {
    recent = undefined
    clearCompare()
    estimatorOpen.value = false
    if (!auth.isAuthenticated) activeTab.value = 'catalog'
  }
  void load()
}, { immediate: true })
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <div :class="embedded ? 'min-w-0' : 'min-h-screen bg-[var(--atelier-surface)]'">
    <!-- Standalone Public Header (only when not embedded in UserShell) -->
    <header
      v-if="!embedded"
      class="border-b border-[var(--atelier-border)] bg-[var(--atelier-surface)]"
    >
      <div class="mx-auto flex min-h-[56px] max-w-7xl items-center justify-between gap-2 px-4 sm:px-6 lg:px-8">
        <RouterLink to="/home" class="inline-flex min-w-0 items-center gap-2 text-sm font-semibold tracking-tight text-[var(--atelier-ink)]" aria-label="Home">
          <PatrickBrand />
        </RouterLink>
        <div class="flex shrink-0 items-center gap-2">
          <button
            type="button"
            class="atelier-btn atelier-btn-ghost h-9 w-9 p-0"
            :aria-label="isDark ? text('切换至浅色', 'Switch to light mode') : text('切换至深色', 'Switch to dark mode')"
            @click="toggleMode"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="xs" aria-hidden="true" />
          </button>
          <LocaleSwitcher />
          <RouterLink to="/keys" class="atelier-btn h-9 px-3" :class="auth.isAuthenticated ? 'atelier-btn-ghost' : 'atelier-btn-primary'">
            {{ text('API 密钥', 'API keys') }}
          </RouterLink>
        </div>
      </div>
    </header>

    <div class="desk-page models-workspace" :role="embedded ? undefined : 'main'" :class="embedded ? 'min-w-0' : 'mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8'">
      <div class="desk-toolbar models-actions mb-2 justify-between">
        <h1 class="desk-heading">{{ text('模型与价格', 'Models & pricing') }}</h1>
        <div class="desk-toolbar">
          <UiButton variant="secondary" @click="estimatorOpen = true">
            <Icon name="calculator" size="xs" aria-hidden="true" />
            <span>{{ text('费用估算', 'Cost estimator') }}</span>
            <span
              v-if="comparedKeys.length"
              class="font-mono tabular-nums"
            >
              {{ comparedKeys.length }}
            </span>
          </UiButton>
          <RouterLink v-if="auth.isAuthenticated" to="/playground" class="atelier-btn atelier-btn-secondary h-9 px-3">
            {{ text('在线调试', 'Playground') }}
          </RouterLink>
          <RouterLink v-if="auth.isAuthenticated" to="/keys?create=1" class="atelier-btn atelier-btn-primary h-9 px-3">
            {{ text('创建密钥', 'Create a key') }}
          </RouterLink>
        </div>
      </div>

      <UiTabs
        v-if="tabs.length > 1"
        v-model="activeTab"
        class="mb-3"
        :tabs="tabs"
        :aria-label="text('模型广场视图', 'Model plaza views')"
      />

      <!-- Tab Content -->
      <p v-if="activeTab === 'catalog' && !enabled" class="py-6 text-sm text-[var(--atelier-ink-secondary)]">
        <Icon name="infoCircle" size="sm" class="inline" aria-hidden="true" />
        {{ text('模型价格目录暂未开放。', 'The pricing catalogue is unavailable.') }}
      </p>
      <ModelPlazaContent
        v-else-if="activeTab === 'catalog'"
        :key="owner"
        hide-heading
        :initial-filters="session?.modelQuery === modelQuery ? session?.filters : undefined"
        :response="data"
        :model-query="modelQuery"
        :loading="loading"
        :error="Boolean(error)"
        :compared-keys="comparedKeys"
        @filters="saveFilters"
        @retry="load(true)"
        @toggle-compare="toggleCompare"
      />
      <ChatModelsView v-else-if="activeTab === 'chat' && auth.isAuthenticated" />
      <AvailableChannelsView v-else-if="activeTab === 'channels' && channelsEnabled" />
    </div>

    <ModelCostCalculator
      :open="estimatorOpen"
      :groups="data?.groups || []"
      :compared-keys="comparedKeys"
      @close="estimatorOpen = false"
      @add-compare="addCompare"
      @remove-compare="removeCompare"
      @clear-compare="clearCompare"
    />
  </div>
</template>

<style scoped>
.models-actions .desk-heading { font-size: 24px; }
.models-actions :deep(.atelier-btn) { height: 36px; min-height: 36px; }
.models-workspace :deep(.catalogue-state[role='alert']) { color: var(--atelier-err); }
.models-workspace :deep(.catalogue-note) { margin-bottom: 8px; }
.models-workspace :deep(.catalogue-toolbar) { padding-bottom: 12px; }
.models-workspace :deep(.catalogue-meta) { padding-block: 8px; }
.models-workspace :deep(.catalogue-meta [role='status']) { font-weight: 600; font-size: 14px; }
.models-workspace :deep(.catalogue-table .numeric) {
  font-weight: 600;
  color: var(--atelier-ink);
  font-variant-numeric: tabular-nums;
}
.models-workspace :deep(.catalogue-table .model-name code) { font-size: 13px; font-weight: 600; }
.models-workspace :deep(.catalogue-table .model-button) { gap: 8px; }
.models-workspace :deep(.catalogue-layout.has-inspector) { gap: 16px; }
.models-workspace :deep(.desktop-detail) { padding: 8px 0 12px 16px; }
.models-workspace :deep(.desktop-detail .detail-actions) { margin-block: 12px; }
.models-workspace :deep(.desktop-detail .price-section .price-block dl) {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}
.models-workspace :deep(.desktop-detail .price-section .price-block dl > div:nth-child(-n+2) dd) {
  margin: 0;
  font-size: 24px;
  line-height: 1.25;
  letter-spacing: -0.03em;
}
.models-workspace :deep(.desktop-detail .price-section .price-block dl > div:nth-child(n+3)) {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  grid-row: auto;
}
.models-workspace :deep(.desktop-detail .price-section .price-block dl > div:nth-child(n+3) dd) { margin: 0; }

@media (min-width: 768px) {
  .models-workspace :deep(.catalogue-toolbar) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(3, min(20%, 160px));
  }
  .models-workspace :deep(.catalogue-table thead th) { padding-block: 4px; }
  .models-workspace :deep(.catalogue-table .column-name) { width: 40%; }
  .models-workspace :deep(.catalogue-table .column-groups) { width: 24%; }
  .models-workspace :deep(.catalogue-table tbody .column-groups) { padding-block: 4px; }
}
@media (max-width: 767px) {
  header .max-w-7xl { flex-wrap: wrap; padding-block: 8px; }
  .models-actions > .desk-toolbar { width: 100%; }
  .models-actions :deep(.atelier-btn) { flex: 1 0 auto; padding-inline: 8px; }
  .models-workspace :deep(.catalogue-table tbody tr) { padding-block: 4px 8px; column-gap: 16px; }
  .models-workspace :deep(.catalogue-table tbody td) { padding-inline: 0; }
  .models-workspace :deep(.catalogue-table tbody .column-groups) { padding-inline-start: 28px; }
  .models-workspace :deep(.catalogue-table .model-button) { min-height: 44px; padding-block: 0; }
  .models-workspace :deep(.catalogue-table tbody td.numeric) {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    font-size: 16px;
    padding-top: 4px;
  }
  .models-workspace :deep(.catalogue-table tbody td.column-output) {
    border-inline-start: 1px solid var(--atelier-border);
    padding-inline-start: 16px;
  }
}
</style>
