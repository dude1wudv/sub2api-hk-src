<template>
  <UiDrawer
    :open="open"
    :title="text('下游对接设置', 'Downstream portal settings')"
    :subtitle="apiKey ? `${apiKey.name} (${maskedKey})` : ''"
    width="lg"
    :close-on-backdrop="!saving"
    :close-on-escape="!saving"
    @close="!saving && emit('close')"
  >
    <form v-if="apiKey" id="downstream-config-form" class="space-y-5" @submit.prevent="submit">
      <!-- Enable Switch -->
      <div class="rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-subtle)]/55 p-4">
        <div class="flex items-start justify-between gap-4">
          <div class="space-y-1">
            <p class="text-sm font-semibold text-[var(--atelier-ink)]">
              {{ text('开启下游独立查询门户', 'Enable dedicated downstream portal') }}
            </p>
            <p class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
              {{
                text(
                  '开启后会生成专属查询链接。下游用户用独立账号密码查看此密钥的额度、限流、账单和脱敏错误日志。生成链接后，账单只通过门户查询。关闭门户会停止门户访问，账单直查仍受限制。',
                  'Enable a dedicated portal where customers sign in to see this key’s quota, rate limits, billed usage, and sanitized errors. Once a link is created, billing lookup requires the portal. Turning it off closes portal access and keeps direct lookup blocked.'
                )
              }}
            </p>
          </div>
          <UiSwitch v-model="form.enabled" :disabled="saving" :aria-label="text('开启下游门户', 'Enable downstream portal')" />
        </div>
      </div>

      <!-- Dedicated Link & Handoff Box -->
      <div v-if="apiKey.downstream_slug || savedMessage" class="space-y-2.5 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-4">
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs font-semibold text-[var(--atelier-ink)]">{{ text('专属访问链接', 'Dedicated portal link') }}</span>
          <span v-if="savedMessage" class="text-xs font-medium text-[var(--atelier-ok)]">{{ savedMessage }}</span>
        </div>

        <div v-if="portalUrl" class="flex flex-wrap items-center gap-2 rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] px-3 py-2">
          <code class="min-w-0 flex-1 break-all font-mono text-xs text-[var(--atelier-ink)]">{{ portalUrl }}</code>
          <UiButton v-if="apiKey.downstream_enabled" type="button" variant="secondary" size="sm" :disabled="saving" @click="copyLink">
            <Icon :name="copiedLink ? 'check' : 'copy'" size="xs" aria-hidden="true" />
            {{ copiedLink ? text('已复制', 'Copied') : text('复制链接', 'Copy URL') }}
          </UiButton>
          <UiButton v-if="apiKey.downstream_enabled" type="button" variant="primary" size="sm" :disabled="saving" @click="copyHandoff">
            <Icon :name="copiedHandoff ? 'check' : 'copy'" size="xs" aria-hidden="true" />
            {{ copiedHandoff ? text('已复制交接信息', 'Copied handoff') : text('复制交接信息（含 API Key）', 'Copy handoff with API key') }}
          </UiButton>
        </div>
        <p v-if="portalUrl && apiKey.downstream_enabled" class="text-xs text-[var(--atelier-ink-secondary)]">
          {{ text('交接信息使用已保存的设置。密码只在本次修改并保存后可复制。', 'Handoff uses saved settings. A password is available to copy after you change and save it here.') }}
        </p>

        <div v-if="apiKey.downstream_slug" class="pt-1">
          <UiCheckbox v-model="form.regenerate_slug" :disabled="saving">
            <span class="text-xs text-[var(--atelier-ink-secondary)]">
              {{ text('保存时重置专属链接（旧链接及已登录会话将立即失效）', 'Regenerate portal URL on save (invalidates old URL and active sessions)') }}
            </span>
          </UiCheckbox>
        </div>
      </div>

      <!-- White-Label Identity & Credentials -->
      <div class="space-y-3.5 rounded-xl border border-[var(--atelier-border)] p-4">
        <h3 class="text-xs font-semibold tracking-wider text-[var(--atelier-ink-muted)] uppercase">
          {{ text('白标名称与登录凭证', 'White-label identity & credentials') }}
        </h3>

        <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
          <span>{{ text('白标页面标题', 'White-label console title') }}</span>
          <input
            v-model.trim="form.title"
            type="text"
            maxlength="100"
            :disabled="saving"
            placeholder="API Usage Console"
            class="atelier-input"
          />
          <span class="text-[11px] font-normal text-[var(--atelier-ink-muted)]">
            {{ text('下游页标签、登录页及仪表盘均显示此标题，不透传主站品牌。', 'Displayed across the portal tab, login page and dashboard with zero upstream branding.') }}
          </span>
        </label>

        <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
            <span>{{ text('下游登录账号', 'Username') }}</span>
            <input
              v-model.trim="form.username"
              type="text"
              minlength="3"
              maxlength="64"
              :required="form.enabled"
              :disabled="saving"
              :placeholder="text('3–64 位字符', '3-64 characters')"
              class="atelier-input"
            />
          </label>

          <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
            <span>
              {{ text('登录密码', 'Password') }}
              <em v-if="apiKey.downstream_has_password" class="ml-1 font-normal not-italic text-[var(--atelier-ink-muted)]">
                ({{ text('留空保持原密码', 'leave blank to keep current') }})
              </em>
            </span>
            <input
              v-model="form.password"
              type="password"
              autocomplete="new-password"
              maxlength="72"
              :required="form.enabled && !apiKey.downstream_has_password"
              :disabled="saving"
              :placeholder="apiKey.downstream_has_password ? text('已配置密码，留空则不修改', 'Leave empty to keep existing') : text('8–72 字节', '8–72 bytes')"
              class="atelier-input"
            />
          </label>
        </div>
      </div>

      <!-- Downstream Billing Multiplier -->
      <div class="space-y-3 rounded-xl border border-[var(--atelier-border)] p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-xs font-semibold tracking-wider text-[var(--atelier-ink-muted)] uppercase">
            {{ text('下游计费倍率', 'Downstream billing multiplier') }}
          </h3>
          <div class="flex items-center gap-1.5">
            <button
              v-for="preset in [0.5, 1, 1.5, 2]"
              :key="preset"
              type="button"
              :disabled="saving"
              class="rounded-md border px-2 py-0.5 font-mono text-[11px] transition-colors"
              :class="Number(form.rate_multiplier) === preset
                ? 'border-[var(--atelier-ink)] bg-[var(--atelier-ink)] text-[var(--atelier-bg)]'
                : 'border-[var(--atelier-border)] text-[var(--atelier-ink-secondary)] hover:bg-[var(--atelier-hover)]'"
              @click="form.rate_multiplier = preset"
            >
              {{ preset }}x
            </button>
          </div>
        </div>

        <label class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
          <span>{{ text('官方标准价倍率（默认 1.0）', 'Multiplier over official standard price (default 1.0)') }}</span>
          <input
            v-model.number="form.rate_multiplier"
            type="number"
            step="any"
            min="0.0001"
            max="1000"
            :disabled="saving"
            class="atelier-input font-mono"
          />
        </label>

        <p class="rounded-lg bg-[var(--atelier-subtle)] px-3 py-2 text-[11px] leading-relaxed text-[var(--atelier-ink-secondary)]">
          {{
            text(
              '双轨计费说明：您的主账号钱包仍按上游实际分组/账号折扣结算；开启下游对接后，此 Key 的限额（Quota & 5h/1d/7d 窗口）及下游门户账单均按「官方标准价 × 下游倍率」扣费并记录快照，后续修改倍率仅影响新请求。',
              'Dual-track billing: your owner wallet still settles at your upstream rate. Key quota, 5h/1d/7d windows and downstream bills deduct Standard Price × Downstream Multiplier, snapshotted per request.'
            )
          }}
        </p>
      </div>

      <!-- Statistics Start Cutoff & Reset -->
      <div class="space-y-3 rounded-xl border border-[var(--atelier-border)] p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-xs font-semibold tracking-wider text-[var(--atelier-ink-muted)] uppercase">
            {{ text('统计起点与额度重置', 'Statistics cutoff & quota reset') }}
          </h3>
          <UiButton type="button" variant="secondary" size="sm" :disabled="saving" @click="applyResetPreset">
            {{ text('从现在统计并清零额度', 'Start from now and reset quota') }}
          </UiButton>
        </div>

        <p class="text-xs text-[var(--atelier-ink-secondary)]">
          {{ text('此预设只更新统计起点和额度。请为新客户创建单独的 API Key。', 'This preset updates the reporting cutoff and quota. Create a separate API key for each new customer.') }}
        </p>

        <p v-if="apiKey.downstream_since" class="text-xs text-[var(--atelier-ink-secondary)]">
          {{ text('当前统计起点：', 'Current cutoff: ') }}
          <span class="font-mono text-[var(--atelier-ink)]">{{ formatDateTime(apiKey.downstream_since) }}</span>
        </p>

        <UiSegmented
          v-model="form.since_mode"
          :options="sinceModeOptions"
          size="sm"
          :aria-label="text('统计起点模式', 'Cutoff mode')"
        />

        <label v-if="form.since_mode === 'custom'" class="flex flex-col gap-1.5 text-xs font-medium text-[var(--atelier-ink-secondary)]">
          <span>{{ text('自定义统计起点时间', 'Custom cutoff time') }}</span>
          <input v-model="form.customSinceLocal" type="datetime-local" :disabled="saving" class="atelier-input font-mono" />
        </label>

        <div class="rounded-lg border border-[var(--atelier-border-subtle)] bg-[var(--atelier-subtle)]/40 p-3">
          <UiCheckbox v-model="form.reset_quota_and_windows" :disabled="saving">
            <span class="text-xs text-[var(--atelier-ink)]">
              {{ text('保存时清零 Key 已用额度与 5h/1d/7d 限流窗口（已用尽的 Key 将自动恢复为启用）', 'Reset quota used & 5h/1d/7d windows on save (reactivates exhausted key)') }}
            </span>
          </UiCheckbox>
        </div>
      </div>

      <p v-if="formError" role="alert" class="rounded-xl border border-[var(--atelier-err)]/30 bg-[var(--atelier-err-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-err)]">
        {{ formError }}
      </p>
    </form>

    <template #footer>
      <UiButton type="button" variant="secondary" size="sm" :disabled="saving" @click="emit('close')">
        {{ text('取消', 'Cancel') }}
      </UiButton>
      <UiButton type="submit" form="downstream-config-form" variant="primary" size="sm" :loading="saving">
        {{ saving ? text('保存中…', 'Saving…') : text('保存设置', 'Save settings') }}
      </UiButton>
    </template>
  </UiDrawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { UiButton, UiCheckbox, UiDrawer, UiSegmented, UiSwitch } from '@/ui'
import Icon from '@/components/icons/Icon.vue'
import { keysAPI } from '@/api/keys'
import { useClipboard } from '@/composables/useClipboard'
import { maskApiKey } from '@/utils/maskApiKey'
import { userFacingError } from '@/utils/userFacingError'
import type { ApiKey } from '@/types'

const props = defineProps<{
  open: boolean
  apiKey: ApiKey | null
}>()

const emit = defineEmits<{
  close: []
  saved: [updated: ApiKey]
}>()

const { locale } = useI18n()
const text = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const { copyToClipboard } = useClipboard()

const saving = ref(false)
const formError = ref('')
const saved = ref(false)
const savedMessage = computed(() => saved.value ? text('已保存', 'Saved') : '')
const savedPassword = ref('')
const copiedLink = ref(false)
const copiedHandoff = ref(false)

const form = reactive({
  enabled: false,
  title: '',
  username: '',
  password: '',
  rate_multiplier: 1.0,
  since_mode: 'keep' as 'now' | 'all_history' | 'keep' | 'custom',
  customSinceLocal: '',
  regenerate_slug: false,
  reset_quota_and_windows: false,
})

const maskedKey = computed(() => (props.apiKey ? maskApiKey(props.apiKey.key) : ''))
const portalUrl = computed(() => {
  const slug = props.apiKey?.downstream_slug
  if (!slug || typeof window === 'undefined') return ''
  return `${window.location.origin}/d/${encodeURIComponent(slug)}`
})

const sinceModeOptions = computed(() => [
  { value: 'keep' as const, label: text('保持当前', 'Keep') },
  { value: 'now' as const, label: text('从现在开始', 'From now') },
  { value: 'all_history' as const, label: text('全部历史', 'All history') },
  { value: 'custom' as const, label: text('自定义时间', 'Custom') },
].map(option => ({ ...option, disabled: saving.value })))

function toLocalDatetimeInput(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (!Number.isFinite(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function formatDateTime(iso: string): string {
  const date = new Date(iso)
  return Number.isFinite(date.getTime()) ? date.toLocaleString(locale.value) : '—'
}

function syncFromKey(key: ApiKey | null) {
  formError.value = ''
  form.password = ''
  if (!key) return
  form.enabled = Boolean(key.downstream_enabled)
  form.title = key.downstream_title || ''
  form.username = key.downstream_username || ''
  form.rate_multiplier = key.downstream_rate_multiplier && key.downstream_rate_multiplier > 0 ? key.downstream_rate_multiplier : 1.0
  form.since_mode = 'keep'
  form.customSinceLocal = toLocalDatetimeInput(key.downstream_since)
  form.regenerate_slug = false
  form.reset_quota_and_windows = false
}

watch(
  [() => props.open, () => props.apiKey?.id],
  ([isOpen]) => {
    saved.value = false
    savedPassword.value = ''
    copiedLink.value = false
    copiedHandoff.value = false
    syncFromKey(isOpen ? props.apiKey : null)
  },
  { immediate: true }
)

watch(
  () => form.enabled,
  (enabled, prev) => {
    if (enabled && !prev && !props.apiKey?.downstream_slug && form.since_mode === 'keep') {
      form.since_mode = 'now'
    }
  }
)

function applyResetPreset() {
  form.since_mode = 'now'
  form.reset_quota_and_windows = true
}

async function copyLink() {
  if (!portalUrl.value || !await copyToClipboard(portalUrl.value)) return
  copiedLink.value = true
  window.setTimeout(() => { copiedLink.value = false }, 1500)
}

async function copyHandoff() {
  const key = props.apiKey
  if (!portalUrl.value || !key?.downstream_enabled) return
  const pwdText = savedPassword.value || text('请单独提供已设置的密码', 'Provide the existing password separately')
  const content = [
    `${text('控制台标题', 'Console')}: ${key.downstream_title || text('API 用量控制台', 'API Usage Console')}`,
    `${text('查询链接', 'Portal URL')}: ${portalUrl.value}`,
    `${text('登录账号', 'Username')}: ${key.downstream_username}`,
    `${text('登录密码', 'Password')}: ${pwdText}`,
    `${text('API Key', 'API Key')}: ${key.key}`,
  ].join('\n')
  if (!await copyToClipboard(content)) return
  copiedHandoff.value = true
  window.setTimeout(() => { copiedHandoff.value = false }, 1500)
}

async function submit() {
  if (!props.apiKey || saving.value) return
  formError.value = ''
  saved.value = false

  const multiplier = Number(form.rate_multiplier)
  if (!Number.isFinite(multiplier) || multiplier < 0.0001 || multiplier > 1000) {
    formError.value = text('请输入 0.0001 至 1000 之间的计费倍率。', 'Enter a billing multiplier from 0.0001 to 1000.')
    return
  }
  const password = form.password
  const passwordBytes = new TextEncoder().encode(password).length
  if (password && (passwordBytes < 8 || passwordBytes > 72)) {
    formError.value = text('密码长度需为 8–72 字节。', 'Use a password between 8 and 72 bytes.')
    return
  }

  if (form.since_mode === 'custom' && !form.customSinceLocal) {
    formError.value = text('请选择自定义统计起点时间。', 'Please select a custom cutoff date/time.')
    return
  }

  saving.value = true
  try {
    const customISO = form.since_mode === 'custom' && form.customSinceLocal
      ? new Date(form.customSinceLocal).toISOString()
      : null
    const updated = await keysAPI.updateDownstream(props.apiKey.id, {
      enabled: form.enabled,
      title: form.title,
      username: form.username,
      password: password || undefined,
      rate_multiplier: multiplier,
      since_mode: form.since_mode,
      since: customISO,
      regenerate_slug: form.regenerate_slug,
      reset_quota_and_windows: form.reset_quota_and_windows,
    })
    syncFromKey(updated)
    if (password) savedPassword.value = password
    saved.value = true
    emit('saved', updated)
  } catch (err) {
    formError.value = userFacingError(err, locale.value, text('保存失败，请检查参数后重试。', 'Failed to save downstream settings.'))
  } finally {
    saving.value = false
  }
}
</script>
