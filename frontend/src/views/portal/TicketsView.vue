<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import {
  TICKET_UNREAD_CHANGED, ticketApi, type SupportTicket, type TicketDetail,
  type TicketDraft, type TicketMessage, type TicketStatus,
} from '@/api/tickets'
import TicketComposer from '@/components/tickets/TicketComposer.vue'
import TicketImage from '@/components/tickets/TicketImage.vue'
import { UiButton, UiTabs } from '@/ui'

const props = withDefaults(defineProps<{ admin?: boolean }>(), { admin: false })
const { locale } = useI18n()
const route = useRoute()
const router = useRouter()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const api = computed(() => ticketApi(props.admin))
const status = computed(() => route.query.status === 'open' || route.query.status === 'closed' ? route.query.status : '')
const page = computed(() => queryNumber(route.query.page) ?? 1)
const selected = computed(() => queryNumber(route.query.ticket))
const tabs = computed(() => [
  { value: 'all', label: copy('全部', 'All') },
  { value: 'open', label: copy('处理中', 'Open') },
  { value: 'closed', label: copy('已关闭', 'Closed') },
])
const creating = ref(false)
const listPanel = ref<HTMLElement>()
const conversationPanel = ref<HTMLElement>()
const rows = ref<SupportTicket[]>([])
const more = ref(false)
const count = ref<number>()
const detail = ref<TicketDetail>()
const listLoading = ref(false)
const detailLoading = ref(false)
const historyLoading = ref(false)
const listError = ref('')
const detailError = ref('')
const actionError = ref('')
const historyError = ref('')
const readError = ref(false)
const saving = ref<'message' | 'status'>()
const composerVersion = ref(0)
const listVersion = ref(0)
const detailVersion = ref(0)
const readInProgress = new Set<string>()
let detailRequest: AbortController | undefined
let countRequest: AbortController | undefined
let timer: number | undefined

function queryNumber(raw: unknown) {
  if (typeof raw !== 'string' || !/^[1-9]\d*$/.test(raw)) return undefined
  const value = Number(raw)
  return Number.isSafeInteger(value) ? value : undefined
}

function go(query: { ticket?: string; page?: string; status?: string }, replace = false) {
  const target = { query: { ...route.query, ...query } }
  return replace ? router.replace(target) : router.push(target)
}

function openTicket(id?: number) {
  creating.value = false
  actionError.value = ''
  void go({ ticket: id ? String(id) : undefined })
}

function changeFilter(value: string) {
  void go({ status: value === 'all' ? undefined : value, page: undefined, ticket: undefined })
}

function changePage(value: number) {
  void go({ page: value > 1 ? String(value) : undefined, ticket: undefined })
}

function toggleNew() {
  actionError.value = ''
  creating.value = !creating.value
  if (creating.value && selected.value) void go({ ticket: undefined })
}

function errorText(error: unknown) {
  const reason = (error as { reason?: string } | null)?.reason
  switch (reason) {
    case 'TICKET_NOT_FOUND': return copy('找不到此工单或用户。', 'Ticket or user not found.')
    case 'TICKET_CLOSED': return copy('请先重新打开工单，再回复。', 'Reopen the ticket before replying.')
    case 'TICKET_IMAGE_SIZE': return copy('图片超过大小限制。请换一张更小的图片。', 'The image exceeds the size limit. Choose a smaller one.')
    case 'TICKET_IMAGE_FORMAT': return copy('请选择有效的 PNG 或 JPEG 图片。', 'Choose a valid PNG or JPEG image.')
    case 'TICKET_INVALID_INPUT': return copy('请检查工单填写内容。', 'Check the ticket fields.')
    default: return copy('操作失败，请重试。', 'Something went wrong. Try again.')
  }
}

function labelStatus(value: TicketStatus) {
  return value === 'open' ? copy('处理中', 'Open') : copy('已关闭', 'Closed')
}

function statusTone(value: TicketStatus) {
  return value === 'open'
    ? 'bg-[var(--atelier-ok-bg)] text-[var(--atelier-ok)]'
    : 'bg-[var(--atelier-subtle)] text-[var(--atelier-ink-secondary)]'
}

function labelAuthor(message: TicketMessage) {
  if (message.staff) return copy('客服', 'Support')
  return props.admin ? copy('用户', 'Requester') : copy('我', 'Me')
}

function formatTime(value: string) {
  return new Date(value).toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'short' })
}

watch([() => props.admin, status, page, listVersion], async (_current, _previous, onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  listLoading.value = true
  listError.value = ''
  rows.value = []
  more.value = false
  try {
    const result = await api.value.list(status.value, page.value, request.signal)
    if (!request.signal.aborted) {
      rows.value = result.items.map(row => detail.value?.ticket.id === row.id &&
        detail.value.ticket.latest_event >= row.latest_event ? detail.value.ticket : row)
      more.value = result.has_more
    }
  } catch (error) {
    if (!request.signal.aborted) listError.value = errorText(error)
  } finally {
    if (!request.signal.aborted) listLoading.value = false
  }
}, { immediate: true })

watch([() => props.admin, selected, detailVersion], async ([admin, id], previous, onCleanup) => {
  const request = new AbortController()
  detailRequest = request
  onCleanup(() => request.abort())
  const sameTicket = previous?.[0] === admin && previous?.[1] === id
  if (!sameTicket) {
    detail.value = undefined
    actionError.value = ''
  }
  detailError.value = ''
  readError.value = false
  historyError.value = ''
  historyLoading.value = false
  detailLoading.value = Boolean(id)
  if (!id) return
  creating.value = false
  try {
    const result = await api.value.detail(id, undefined, request.signal)
    if (!request.signal.aborted) {
      detail.value = result
      void readSelected()
    }
  } catch (error) {
    if (!request.signal.aborted) detailError.value = errorText(error)
  } finally {
    if (!request.signal.aborted) detailLoading.value = false
  }
}, { immediate: true })

async function loadHistory() {
  const current = detail.value
  const signal = detailRequest?.signal
  if (!current?.next_before || !signal || historyLoading.value) return
  historyError.value = ''
  historyLoading.value = true
  try {
    const older = await api.value.detail(current.ticket.id, current.next_before, signal)
    if (!signal.aborted && detail.value) {
      detail.value = {
        ...detail.value,
        messages: [...older.messages, ...detail.value.messages],
        next_before: older.next_before,
      }
    }
  } catch (error) {
    if (!signal.aborted) historyError.value = errorText(error)
  } finally {
    if (!signal.aborted) historyLoading.value = false
  }
}

async function readSelected() {
  const viewed = detail.value?.ticket
  const admin = props.admin
  if (!viewed?.unread || viewed.id !== selected.value || document.hidden) return
  const key = `${admin}/${viewed.id}/${viewed.latest_event}`
  if (readInProgress.has(key)) return
  readInProgress.add(key)
  readError.value = false
  try {
    await api.value.markRead(viewed.id, viewed.latest_event)
    if (props.admin === admin) {
      for (const row of rows.value) {
        if (row.id === viewed.id && row.latest_event <= viewed.latest_event) row.unread = false
      }
      const current = detail.value?.ticket
      if (current?.id === viewed.id && current.latest_event <= viewed.latest_event) current.unread = false
    }
    updateUnread()
  } catch {
    if (props.admin === admin && detail.value?.ticket.id === viewed.id && detail.value.ticket.unread) {
      readError.value = true
    }
  } finally {
    readInProgress.delete(key)
  }
}

async function refreshCount() {
  countRequest?.abort()
  const request = new AbortController()
  countRequest = request
  try {
    const result = await api.value.count(request.signal)
    if (!request.signal.aborted) count.value = result
  } catch {
    if (!request.signal.aborted) count.value = undefined
  }
}

function updateUnread() {
  window.dispatchEvent(new Event(TICKET_UNREAD_CHANGED))
  void refreshCount()
}

function checkUnread() {
  if (document.hidden) return
  void refreshCount()
  void readSelected()
}

function refresh() {
  listVersion.value++
  detailVersion.value++
}

async function send(draft: TicketDraft) {
  if (saving.value) return
  const newTicket = creating.value
  const id = selected.value
  if (!newTicket && (!id || detail.value?.ticket.id !== id)) return
  const client = api.value
  const path = route.path
  saving.value = 'message'
  actionError.value = ''
  try {
    if (newTicket) {
      const newId = await client.create(draft)
      if (route.path === path && creating.value) {
        creating.value = false
        await go({ ticket: String(newId), status: undefined, page: undefined }, true)
      }
    } else if (id) {
      await client.reply(id, draft)
    }
    composerVersion.value++
    refresh()
    updateUnread()
  } catch (error) {
    actionError.value = errorText(error)
    if ((error as { reason?: string } | null)?.reason === 'TICKET_CLOSED') refresh()
  } finally {
    saving.value = undefined
  }
}

async function changeStatus() {
  const ticket = detail.value?.ticket
  if (!ticket || ticket.id !== selected.value || saving.value) return
  saving.value = 'status'
  actionError.value = ''
  try {
    await api.value.setStatus(ticket.id, ticket.status === 'open' ? 'closed' : 'open')
    refresh()
    updateUnread()
  } catch (error) {
    actionError.value = errorText(error)
  } finally {
    saving.value = undefined
  }
}

watch(() => props.admin, () => {
  creating.value = false
  count.value = undefined
  void refreshCount()
})

watch([selected, creating], ([id, newTicket], [previousId]) => {
  const panel = id || newTicket ? conversationPanel.value : listPanel.value
  const previousRow = !id && !newTicket && previousId
    ? panel?.querySelector<HTMLElement>(`[data-ticket-id="${previousId}"]`)
    : undefined
  const target = previousRow || panel
  target?.focus({ preventScroll: true })
  if (window.matchMedia?.('(max-width: 1023px)').matches) {
    target?.scrollIntoView?.({ block: 'nearest' })
  }
}, { flush: 'post' })

onMounted(() => {
  void refreshCount()
  document.addEventListener('visibilitychange', checkUnread)
  timer = window.setInterval(() => {
    checkUnread()
  }, 45_000)
})

onUnmounted(() => {
  window.clearInterval(timer)
  document.removeEventListener('visibilitychange', checkUnread)
  countRequest?.abort()
})
</script>

<template>
  <section class="mx-auto min-w-0 max-w-[1240px] space-y-4 pb-10 text-[var(--atelier-ink)] sm:space-y-5">
    <header class="flex flex-wrap justify-between gap-3" :class="admin ? 'items-center' : 'items-end border-b border-[var(--atelier-border-strong)] pb-4'">
      <div class="min-w-0">
        <h1 class="break-words text-2xl font-semibold tracking-tight" :class="{ 'sm:text-3xl': !admin }">
          {{ admin ? copy('工单管理', 'Support tickets') : copy('我的工单', 'My tickets') }}
        </h1>
        <p v-if="count !== undefined && count > 0" aria-live="polite" class="mt-1 text-sm text-[var(--atelier-ink-secondary)]" :class="{ 'font-medium tabular-nums': !admin }">
          {{ copy(`${count} 个工单有新动态`, `${count} unread ${count === 1 ? 'ticket' : 'tickets'}`) }}
        </p>
      </div>
      <div class="flex flex-wrap gap-2" :class="{ 'hidden lg:flex': creating || selected }">
        <UiButton v-if="!selected && !creating" size="lg" variant="secondary" :disabled="!!saving || listLoading" @click="refresh(); checkUnread()">{{ copy('刷新', 'Refresh') }}</UiButton>
        <UiButton v-if="!creating" size="lg" :disabled="!!saving" @click="toggleNew">
          {{ copy('新建工单', 'New ticket') }}
        </UiButton>
      </div>
    </header>

    <div class="grid items-start gap-4 lg:grid-cols-[minmax(18rem,1fr)_minmax(0,2fr)]">
      <section
        ref="listPanel" tabindex="-1" :aria-label="copy('工单列表', 'Ticket list')"
        class="min-w-0 scroll-mt-20 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
        :class="[admin ? 'atelier-surface' : 'border-y border-[var(--atelier-border)] bg-[var(--atelier-surface)]', { 'hidden lg:block': creating || selected }]"
      >
        <div class="min-w-0 px-3" :class="{ 'bg-[var(--atelier-subtle)]': !admin }">
          <UiTabs
            :model-value="status || 'all'" :tabs="tabs" :aria-label="copy('工单状态', 'Ticket status')"
            class="[&_[role=tab]]:min-h-11 [&_[role=tab]]:min-w-11 [&_[role=tab]]:justify-center [&_[role=tab]:focus-visible]:outline [&_[role=tab]:focus-visible]:outline-2 [&_[role=tab]:focus-visible]:-outline-offset-2 [&_[role=tab]:focus-visible]:outline-[var(--atelier-focus)]"
            @update:model-value="changeFilter"
          />
        </div>
        <p v-if="listLoading" role="status" class="p-4 text-sm text-[var(--atelier-ink-secondary)]">{{ copy('正在加载工单…', 'Loading tickets…') }}</p>
        <div v-else-if="listError" class="space-y-2 p-4 text-sm">
          <p role="alert">{{ listError }}</p>
          <UiButton size="lg" variant="secondary" @click="refresh">{{ copy('重试', 'Retry') }}</UiButton>
        </div>
        <p v-else-if="!rows.length" class="p-4 text-sm text-[var(--atelier-ink-secondary)]">{{ copy('这里还没有工单。', 'There are no tickets here yet.') }}</p>
        <ul v-else class="divide-y divide-[var(--atelier-border)]">
          <li v-for="ticket in rows" :key="ticket.id">
            <UiButton
              size="lg" variant="ghost" block :data-ticket-id="ticket.id" :aria-current="selected === ticket.id ? 'true' : undefined"
              :disabled="!!saving"
              class="!h-auto min-h-16 scroll-mt-20 !justify-start !rounded-none !whitespace-normal px-4 py-3 text-left focus-visible:!-outline-offset-2"
              :class="{ '!bg-[var(--atelier-hover)]': selected === ticket.id }" @click="openTicket(ticket.id)"
            >
              <span class="grid w-full min-w-0 gap-1.5">
                <span class="flex items-start justify-between gap-2">
                  <span class="min-w-0 text-base font-medium leading-snug text-[var(--atelier-ink)] [overflow-wrap:anywhere]">{{ ticket.subject }}</span>
                  <span v-if="ticket.unread" class="shrink-0 rounded-[var(--radius-control)] bg-[var(--atelier-info-bg)] px-2 py-1 text-xs font-medium text-[var(--atelier-info)]">{{ copy('未读', 'Unread') }}</span>
                </span>
                <span class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
                  <span class="rounded-[var(--radius-control)] px-2 py-0.5 font-medium" :class="statusTone(ticket.status)">{{ labelStatus(ticket.status) }}</span>
                  <span>#{{ ticket.id }}</span>
                  <span v-if="admin">{{ copy('用户', 'User') }} #{{ ticket.user_id }}</span>
                  <time :datetime="ticket.updated_at">{{ formatTime(ticket.updated_at) }}</time>
                </span>
              </span>
            </UiButton>
          </li>
        </ul>
        <div v-if="!listLoading && (page > 1 || more)" class="flex items-center justify-between gap-2 border-t border-[var(--atelier-border)] p-3">
          <UiButton size="lg" variant="secondary" :disabled="page <= 1 || !!saving" @click="changePage(page - 1)">{{ copy('上一页', 'Previous') }}</UiButton>
          <UiButton size="lg" variant="secondary" :disabled="!more || !!saving" @click="changePage(page + 1)">{{ copy('下一页', 'Next') }}</UiButton>
        </div>
      </section>

      <section
        v-if="creating || selected" ref="conversationPanel" tabindex="-1"
        :aria-label="creating ? copy('新建工单', 'New ticket') : copy('工单对话', 'Ticket conversation')"
        class="min-w-0 scroll-mt-20 p-4 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)] sm:p-5"
        :class="admin ? 'atelier-surface space-y-5' : 'space-y-4 border-y border-[var(--atelier-border)] bg-[var(--atelier-surface)]'"
      >
        <div v-if="selected" class="flex flex-wrap gap-2">
          <UiButton size="lg" variant="secondary" :disabled="!!saving" @click="openTicket()">
            {{ copy('返回工单列表', 'Back to tickets') }}
          </UiButton>
          <UiButton v-if="detail" size="lg" variant="ghost" :disabled="!!saving || detailLoading" @click="refresh(); checkUnread()">
            {{ copy('刷新', 'Refresh') }}
          </UiButton>
        </div>
        <template v-if="creating">
          <header class="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--atelier-border)] pb-4">
            <h2 class="text-xl font-semibold">{{ copy('新建工单', 'New ticket') }}</h2>
            <UiButton size="lg" variant="secondary" :disabled="!!saving" @click="toggleNew">{{ copy('取消新建', 'Cancel new ticket') }}</UiButton>
          </header>
          <p v-if="actionError" role="alert" class="text-sm text-[var(--atelier-err)]">{{ actionError }}</p>
          <TicketComposer :admin="admin" create :busy="!!saving" @submit="send" />
        </template>
        <p v-else-if="detailLoading && !detail" role="status" class="text-sm text-[var(--atelier-ink-secondary)]">
          {{ copy('正在加载对话…', 'Loading conversation…') }}
        </p>
        <template v-else-if="detail">
          <header class="flex flex-col gap-3 border-b border-[var(--atelier-border)] pb-4 sm:flex-row sm:items-start sm:justify-between">
            <div class="min-w-0">
              <h2 class="text-xl font-semibold leading-snug [overflow-wrap:anywhere]">{{ detail.ticket.subject }}</h2>
              <p class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-[var(--atelier-ink-secondary)]">
                <span class="rounded-[var(--radius-control)] px-2 py-0.5 text-xs font-medium" :class="statusTone(detail.ticket.status)">{{ labelStatus(detail.ticket.status) }}</span>
                <span>#{{ detail.ticket.id }}</span>
                <span v-if="admin">{{ copy('用户', 'User') }} #{{ detail.ticket.user_id }}</span>
              </p>
            </div>
            <UiButton
              size="lg" :variant="detail.ticket.status === 'open' ? 'secondary' : 'primary'"
              class="self-start" :loading="saving === 'status'" :disabled="!!saving || detailLoading || !!detailError"
              @click="changeStatus"
            >
              {{ detail.ticket.status === 'open' ? copy('关闭工单', 'Close ticket') : copy('重新打开', 'Reopen') }}
            </UiButton>
          </header>
          <p v-if="readError" role="status" class="text-sm text-[var(--atelier-ink-secondary)]">
            {{ copy('暂时没能标记已读，可刷新重试。', 'Could not mark as read. Refresh to retry.') }}
          </p>
          <UiButton v-if="detail.next_before" variant="secondary" size="lg" :loading="historyLoading" @click="loadHistory">{{ copy('加载更早消息', 'Load earlier messages') }}</UiButton>
          <p v-if="historyError" role="alert" class="text-sm">{{ historyError }}</p>
          <ol :key="detail.ticket.id" class="space-y-3">
            <li
              v-for="message in detail.messages" :key="message.id"
              class="min-w-0"
              :class="message.kind === 'message'
                ? (admin ? 'atelier-surface-subtle p-3 sm:p-4' : 'border-l-2 border-[var(--atelier-border-strong)] bg-[var(--atelier-subtle)] px-3 py-2.5 sm:px-4')
                : 'border-y border-[var(--atelier-border)] px-1 py-2'"
            >
              <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <span class="min-w-0 break-words text-sm font-semibold">{{ labelAuthor(message) }}</span>
                <time class="text-xs text-[var(--atelier-ink-secondary)]" :datetime="message.created_at">{{ formatTime(message.created_at) }}</time>
              </div>
              <p v-if="message.kind !== 'message'" class="mt-2 text-sm text-[var(--atelier-ink-secondary)]">
                {{ message.kind === 'closed' ? copy('关闭了工单', 'Closed the ticket') : copy('重新打开了工单', 'Reopened the ticket') }}
              </p>
              <p v-else-if="message.body" class="mt-2 whitespace-pre-wrap text-base leading-relaxed [overflow-wrap:anywhere]">{{ message.body }}</p>
              <TicketImage v-if="message.has_image" :admin="admin" :ticket-id="detail.ticket.id" :message-id="message.id" />
            </li>
          </ol>
          <p v-if="actionError" role="alert" class="text-sm text-[var(--atelier-err)]">{{ actionError }}</p>
          <TicketComposer
            v-show="detail.ticket.status === 'open'"
            :key="`${admin}/${detail.ticket.id}/${composerVersion}`"
            :busy="detail.ticket.status !== 'open' || !!saving || detailLoading || !!detailError" @submit="send"
          />
          <p v-if="detail.ticket.status === 'closed'" class="border-t border-[var(--atelier-border)] pt-4 text-sm text-[var(--atelier-ink-secondary)]">
            {{ copy('工单已关闭。重新打开后可以继续回复。', 'This ticket is closed. Reopen it to continue replying.') }}
          </p>
        </template>
        <div v-if="detailError" class="space-y-2 text-sm">
          <p role="alert">{{ detailError }}</p>
          <UiButton size="lg" variant="secondary" @click="refresh">{{ copy('重试', 'Retry') }}</UiButton>
        </div>
      </section>
      <div v-else class="hidden min-w-0 text-sm text-[var(--atelier-ink-secondary)] lg:block" :class="admin ? 'atelier-surface p-5' : 'border-y border-[var(--atelier-border)] bg-[var(--atelier-subtle)] p-4'">
        {{ copy('从列表选择一张工单，查看或回复。', 'Select a ticket to read or reply.') }}
      </div>
    </div>
  </section>
</template>
