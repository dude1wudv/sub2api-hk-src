<template>
  <section
    id="account-personal-api-key"
    class="atelier-surface scroll-mt-16 overflow-hidden"
    data-testid="portal-personal-api-key-card"
    :aria-label="copy('个人接口密钥', 'Personal API key')"
  >
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--atelier-border)] px-6 py-4">
      <div>
        <div class="flex items-center gap-2">
          <h2 class="text-[15px] font-semibold tracking-[-0.015em] text-[var(--atelier-ink)]">
            {{ copy('个人接口密钥（uak_）', 'Personal API Key (uak_)') }}
          </h2>
          <span
            class="inline-flex items-center gap-1.5 rounded-full bg-[var(--atelier-subtle)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--atelier-ink-secondary)]"
          >
            <UiStatusDot :tone="status.exists ? 'ok' : 'neutral'" />
            {{ status.exists ? copy('已签发', 'Active') : copy('未创建', 'Not created') }}
          </span>
        </div>
        <p class="mt-0.5 text-xs text-[var(--atelier-ink-muted)]">
          {{
            copy(
              '用于自动化脚本与客户端调用个人面板 API（默认只读；不可访问 2FA、密码、充值、团队协作或管理接口）。',
              'For scripts and tools calling your personal account APIs (read-only by default; blocked from 2FA, password, redeem, teams, and admin endpoints).',
            )
          }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <UiButton
          variant="secondary"
          size="sm"
          type="button"
          :disabled="busy"
          data-testid="personal-key-generate-btn"
          @click="openGenerateModal"
        >
          {{ status.exists ? copy('重置密钥', 'Rotate key') : copy('生成密钥', 'Generate key') }}
        </UiButton>
        <UiButton
          v-if="status.exists"
          variant="ghost"
          size="sm"
          type="button"
          :disabled="busy"
          data-testid="personal-key-revoke-btn"
          @click="confirmRevoke = true"
        >
          {{ copy('吊销', 'Revoke') }}
        </UiButton>
      </div>
    </header>

    <div class="space-y-4 px-6 py-4">
      <p
        v-if="actionError"
        class="rounded-xl border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-err)]"
        role="alert"
      >
        {{ actionError }}
      </p>
      <p
        v-if="actionSuccess"
        class="rounded-xl border border-[var(--atelier-ok)]/25 bg-[var(--atelier-ok-bg)] px-3.5 py-2.5 text-xs text-[var(--atelier-ok)]"
        role="status"
      >
        {{ actionSuccess }}
      </p>

      <!-- One-time plaintext reveal banner -->
      <div
        v-if="revealedKey"
        class="space-y-2.5 rounded-xl border border-[var(--atelier-warn)]/35 bg-[var(--atelier-warn-bg)] p-4"
        data-testid="personal-key-reveal"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong class="text-xs font-semibold text-[var(--atelier-warn)]">
            {{ copy('请立即复制保存，该明文密钥关闭后将不再显示', 'Copy and store this key now — it will not be shown again') }}
          </strong>
          <div class="flex items-center gap-2">
            <UiButton variant="secondary" size="sm" type="button" @click="copyRevealedKey">
              {{ copied ? copy('已复制', 'Copied') : copy('复制密钥', 'Copy key') }}
            </UiButton>
            <UiButton variant="ghost" size="sm" type="button" @click="revealedKey = ''">
              {{ copy('隐藏', 'Dismiss') }}
            </UiButton>
          </div>
        </div>
        <code class="block break-all rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-surface)] px-3 py-2 font-mono text-xs text-[var(--atelier-ink)]">
          {{ revealedKey }}
        </code>
      </div>

      <!-- Status details -->
      <div v-if="status.exists" class="space-y-3">
        <div class="grid grid-cols-1 gap-3 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-canvas)] p-3.5 text-xs sm:grid-cols-3">
          <div>
            <span class="block text-[11px] text-[var(--atelier-ink-muted)]">{{ copy('密钥前缀', 'Key prefix') }}</span>
            <strong class="mt-0.5 block font-mono text-[var(--atelier-ink)]">{{ status.key_prefix || 'uak_***' }}</strong>
          </div>
          <div>
            <span class="block text-[11px] text-[var(--atelier-ink-muted)]">{{ copy('权限范围', 'Scope') }}</span>
            <strong class="mt-0.5 block text-[var(--atelier-ink)]">
              {{ status.allow_api_key_write ? copy('只读 + API Key 管理写权限', 'Read-only + API Key write') : copy('仅只读接口', 'Read-only endpoints') }}
            </strong>
          </div>
          <div>
            <span class="block text-[11px] text-[var(--atelier-ink-muted)]">{{ copy('最近使用', 'Last used') }}</span>
            <strong class="mt-0.5 block font-mono text-[var(--atelier-ink)]">
              {{ status.last_used_at ? formatTimestamp(status.last_used_at) : copy('尚未使用', 'Never used') }}
              <span v-if="status.last_used_ip" class="font-normal text-[var(--atelier-ink-muted)]">({{ status.last_used_ip }})</span>
            </strong>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--atelier-border)] px-4 py-3">
          <div class="max-w-xl">
            <strong class="block text-xs font-medium text-[var(--atelier-ink)]">
              {{ copy('允许管理 API Key（创建 / 修改 / 删除）', 'Allow API key write operations (create / update / delete)') }}
            </strong>
            <small class="text-[11px] text-[var(--atelier-ink-muted)]">
              {{
                copy(
                  '关闭后密钥退回纯只读；重新开启需要二次身份验证。',
                  'Disabling reverts immediately to read-only; enabling requires identity verification.',
                )
              }}
            </small>
          </div>
          <label class="inline-flex cursor-pointer items-center gap-2 text-xs font-medium text-[var(--atelier-ink)]">
            <input
              type="checkbox"
              class="h-4 w-4 accent-[var(--atelier-ink)]"
              :checked="status.allow_api_key_write"
              :disabled="busy"
              data-testid="personal-key-write-toggle"
              @change="handleToggleWrite(($event.target as HTMLInputElement).checked)"
            />
            <span>{{ status.allow_api_key_write ? copy('已开启', 'Enabled') : copy('已关闭', 'Disabled') }}</span>
          </label>
        </div>
      </div>

      <p v-else class="text-xs text-[var(--atelier-ink-muted)]">
        {{
          copy(
            '每个账户最多保留 1 个个人接口密钥，使用方式：Authorization: Bearer uak_... 或 X-User-API-Key: uak_...。',
            'Each account has at most one personal API key. Send it via Authorization: Bearer uak_... or X-User-API-Key: uak_....',
          )
        }}
      </p>
    </div>

    <!-- Generate / Rotate / Upgrade Verification Dialog -->
    <PortalAccountDialog
      v-if="modalMode !== null"
      :title="modalTitle"
      :busy="busy"
      :close-label="copy('关闭', 'Close')"
      @close="closeModal"
    >
      <p v-if="modalError" class="portal-account-error" role="alert">{{ modalError }}</p>
      <form class="portal-account-form" @submit.prevent="submitModal">
        <p class="portal-account-note">
          {{
            modalMode === 'upgrade'
              ? copy('开启 API Key 写权限属于高危操作，请完成身份验证。若您近期已通过通行密钥/2FA 二次验证，可直接提交。', 'Enabling API key write permission requires identity verification. If you have an active step-up grant, you may submit directly.')
              : status.exists
                ? copy('重置密钥将立即使旧密钥失效。请验证身份后继续。', 'Rotating immediately revokes your previous key. Verify your identity to continue.')
                : copy('生成个人接口密钥需要验证账户身份。若启用了 2FA 请输入 6 位动态码，否则输入账户登录密码。', 'Generating a personal API key requires verification. Enter your 6-digit TOTP code if 2FA is enabled, or your account password.')
          }}
        </p>

        <label v-if="modalMode === 'generate'" class="portal-account-check">
          <input v-model="draftAllowWrite" type="checkbox" :disabled="busy" />
          <span>{{ copy('同时授予 API Key 写权限（创建/编辑/删除 API Key）', 'Also grant API key write permission (create/edit/delete API keys)') }}</span>
        </label>

        <label>
          {{ copy('2FA 验证码（已开启 2FA 时填写）', '2FA code (if 2FA is enabled)') }}
          <input
            v-model="draftTotpCode"
            class="portal-account-input"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="8"
            :placeholder="copy('6 位数字验证码（未开 2FA 可留空）', '6-digit code (optional if 2FA is off)')"
            :disabled="busy"
          />
        </label>

        <label>
          {{ copy('账户登录密码（未开启 2FA 时填写）', 'Account password (if 2FA is disabled)') }}
          <input
            v-model="draftPassword"
            class="portal-account-input"
            type="password"
            autocomplete="current-password"
            :placeholder="copy('已开启 2FA 或免密登录可留空', 'Optional if using 2FA or passwordless login')"
            :disabled="busy"
          />
        </label>

        <div class="portal-account-form__actions">
          <button type="button" class="portal-account-action" :disabled="busy" @click="closeModal">
            {{ copy('取消', 'Cancel') }}
          </button>
          <button type="submit" class="portal-account-action portal-account-action--primary" :disabled="busy">
            {{ busy ? copy('处理中…', 'Processing…') : copy('确认执行', 'Confirm') }}
          </button>
        </div>
      </form>
    </PortalAccountDialog>

    <!-- Revoke Confirmation Dialog -->
    <PortalAccountDialog
      v-if="confirmRevoke"
      :title="copy('吊销个人接口密钥', 'Revoke personal API key')"
      :busy="busy"
      :close-label="copy('关闭', 'Close')"
      @close="confirmRevoke = false"
    >
      <div class="portal-account-form">
        <p class="portal-account-note">
          {{ copy('吊销后所有使用该 uak_ 密钥的脚本将立即收到 401 未授权响应，操作不可撤销。', 'All scripts using this uak_ key will immediately receive 401 Unauthorized. This cannot be undone.') }}
        </p>
        <div class="portal-account-form__actions">
          <button type="button" class="portal-account-action" :disabled="busy" @click="confirmRevoke = false">
            {{ copy('取消', 'Cancel') }}
          </button>
          <button
            type="button"
            class="portal-account-action portal-account-action--danger"
            :disabled="busy"
            data-testid="personal-key-revoke-confirm"
            @click="revokeKey"
          >
            {{ busy ? copy('吊销中…', 'Revoking…') : copy('确认吊销', 'Revoke key') }}
          </button>
        </div>
      </div>
    </PortalAccountDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { personalApiKeyAPI, type PersonalAPIKeyStatus, type PersonalAPIKeyVerification } from '@/api/personalApiKey'
import { UiButton, UiStatusDot } from '@/ui'
import { extractApiErrorMessage } from '@/utils/apiError'
import PortalAccountDialog from './PortalAccountDialog.vue'

const { locale } = useI18n()
const copy = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)

const status = ref<PersonalAPIKeyStatus>({ exists: false, allow_api_key_write: false })
const busy = ref(false)
const actionError = ref('')
const actionSuccess = ref('')
const revealedKey = ref('')
const copied = ref(false)

const modalMode = ref<'generate' | 'upgrade' | null>(null)
const modalError = ref('')
const draftAllowWrite = ref(false)
const draftPassword = ref('')
const draftTotpCode = ref('')
const confirmRevoke = ref(false)

const modalTitle = computed(() => {
  if (modalMode.value === 'upgrade') return copy('开启 API Key 写权限', 'Enable API key write scope')
  return status.value.exists ? copy('重置个人接口密钥', 'Rotate personal API key') : copy('生成个人接口密钥', 'Generate personal API key')
})

function formatTimestamp(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(locale.value.startsWith('zh') ? 'zh-CN' : 'en-US', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

async function loadStatus() {
  try {
    const res = await personalApiKeyAPI.getStatus()
    status.value = {
      exists: Boolean(res?.exists),
      key_prefix: res?.key_prefix,
      allow_api_key_write: Boolean(res?.allow_api_key_write),
      created_at: res?.created_at ?? null,
      updated_at: res?.updated_at ?? null,
      last_used_at: res?.last_used_at ?? null,
      last_used_ip: res?.last_used_ip ?? null,
    }
  } catch {
    // Non-blocking initial load.
  }
}

function openGenerateModal() {
  actionError.value = ''
  actionSuccess.value = ''
  modalError.value = ''
  draftAllowWrite.value = status.value.allow_api_key_write
  draftPassword.value = ''
  draftTotpCode.value = ''
  modalMode.value = 'generate'
}

function closeModal() {
  if (busy.value) return
  modalMode.value = null
  modalError.value = ''
  draftPassword.value = ''
  draftTotpCode.value = ''
}

function buildVerification(): PersonalAPIKeyVerification | undefined {
  const v: PersonalAPIKeyVerification = {}
  if (draftTotpCode.value.trim()) v.totp_code = draftTotpCode.value.trim()
  if (draftPassword.value) v.password = draftPassword.value
  return v.totp_code || v.password ? v : undefined
}

async function submitModal() {
  if (busy.value || !modalMode.value) return
  busy.value = true
  modalError.value = ''
  actionError.value = ''
  actionSuccess.value = ''
  try {
    const verification = buildVerification()
    if (modalMode.value === 'generate') {
      const res = await personalApiKeyAPI.createOrRegenerate({
        allow_api_key_write: draftAllowWrite.value,
        verification,
      })
      revealedKey.value = res.key
      copied.value = false
      status.value = res.status
      actionSuccess.value = res.regenerated
        ? copy('个人接口密钥已重置，旧密钥立即失效。', 'Personal API key rotated; the previous key is now revoked.')
        : copy('个人接口密钥已生成。', 'Personal API key generated.')
    } else {
      const updated = await personalApiKeyAPI.updatePermissions({
        allow_api_key_write: true,
        verification,
      })
      status.value = updated
      actionSuccess.value = copy('已开启 API Key 写权限。', 'API key write permission enabled.')
    }
    closeModal()
  } catch (err) {
    modalError.value = extractApiErrorMessage(err, copy('身份验证失败或操作被拒绝，请检查密码/验证码。', 'Verification failed or action rejected.'))
  } finally {
    busy.value = false
  }
}

async function handleToggleWrite(nextEnabled: boolean) {
  actionError.value = ''
  actionSuccess.value = ''
  if (nextEnabled) {
    modalError.value = ''
    draftPassword.value = ''
    draftTotpCode.value = ''
    modalMode.value = 'upgrade'
    return
  }
  busy.value = true
  try {
    status.value = await personalApiKeyAPI.updatePermissions({ allow_api_key_write: false })
    actionSuccess.value = copy('已关闭 API Key 写权限，当前密钥仅限只读。', 'API key write permission disabled; key is now read-only.')
  } catch (err) {
    actionError.value = extractApiErrorMessage(err, copy('更新权限失败。', 'Failed to update permissions.'))
  } finally {
    busy.value = false
  }
}

async function revokeKey() {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  actionSuccess.value = ''
  try {
    await personalApiKeyAPI.revoke()
    revealedKey.value = ''
    confirmRevoke.value = false
    status.value = { exists: false, allow_api_key_write: false }
    actionSuccess.value = copy('个人接口密钥已吊销。', 'Personal API key revoked.')
  } catch (err) {
    actionError.value = extractApiErrorMessage(err, copy('吊销密钥失败。', 'Failed to revoke key.'))
  } finally {
    busy.value = false
  }
}

async function copyRevealedKey() {
  if (!revealedKey.value) return
  try {
    await navigator.clipboard.writeText(revealedKey.value)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch {
    copied.value = false
  }
}

onMounted(() => {
  void loadStatus()
})
</script>
