<template>
  <div ref="containerRef" class="relative" data-testid="group-watch-inbox">
    <button
      type="button"
      class="relative inline-flex h-8 w-8 items-center justify-center rounded-lg text-[var(--atelier-ink-secondary)] transition-colors hover:bg-[var(--atelier-hover)] hover:text-[var(--atelier-ink)]"
      :class="{ 'text-[var(--atelier-ink)]': unreadCount > 0 }"
      :aria-label="copy('分组订阅通知', 'Group watch notifications')"
      :aria-expanded="open"
      :title="copy('分组订阅通知', 'Group watch notifications')"
      @click="toggleOpen"
    >
      <Icon name="eye" size="sm" aria-hidden="true" />
      <span
        v-if="unreadCount > 0"
        class="absolute right-1.5 top-1.5 inline-flex h-1.5 w-1.5 rounded-full bg-[var(--atelier-warn)]"
      />
    </button>

    <div
      v-if="open"
      class="absolute right-0 top-full z-50 mt-2 w-[340px] max-w-[calc(100vw-2rem)] overflow-hidden rounded-2xl border border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] shadow-[var(--atelier-shadow-md)]"
      role="dialog"
      :aria-label="copy('分组监控通知', 'Group watch alerts')"
    >
      <header class="flex items-center justify-between gap-2 border-b border-[var(--atelier-border)] bg-[var(--atelier-canvas)] px-4 py-3">
        <div>
          <strong class="block text-xs font-semibold text-[var(--atelier-ink)]">
            {{ copy('分组关注通知', 'Group Watch Alerts') }}
          </strong>
          <small class="text-[11px] text-[var(--atelier-ink-muted)]">
            {{
              unreadCount > 0
                ? copy(`${unreadCount} 条未读变动`, `${unreadCount} unread updates`)
                : copy('订阅分组的调价与异常变动将显示在此处', 'Price & health alerts for watched groups')
            }}
          </small>
        </div>
        <button
          v-if="unreadCount > 0"
          type="button"
          class="rounded-lg px-2 py-1 text-[11px] font-medium text-[var(--atelier-ink-secondary)] hover:bg-[var(--atelier-hover)] hover:text-[var(--atelier-ink)]"
          :disabled="loading"
          @click="markAllRead"
        >
          {{ copy('全部已读', 'Mark all read') }}
        </button>
      </header>

      <div class="max-h-[360px] overflow-y-auto divide-y divide-[var(--atelier-border-subtle)]">
        <div v-if="loading && items.length === 0" class="py-10 text-center text-xs text-[var(--atelier-ink-muted)]">
          {{ copy('加载中…', 'Loading…') }}
        </div>
        <div v-else-if="items.length === 0" class="px-4 py-8 text-center">
          <p class="text-xs text-[var(--atelier-ink-muted)]">
            {{ copy('暂无分组变动通知', 'No group watch alerts yet') }}
          </p>
          <RouterLink
            to="/channel-status"
            class="mt-2 inline-block text-xs font-medium text-[var(--atelier-ink)] underline underline-offset-2"
            @click="open = false"
          >
            {{ copy('前往渠道监控订阅分组', 'Subscribe to groups in Channel Monitor') }}
          </RouterLink>
        </div>
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          class="flex w-full items-start gap-2.5 px-4 py-3 text-left transition-colors hover:bg-[var(--atelier-hover)]"
          :class="{ 'bg-[var(--atelier-canvas)]/70': !item.read_at }"
          @click="markOneRead(item)"
        >
          <span
            class="mt-1.5 h-2 w-2 shrink-0 rounded-full"
            :class="eventDotClass(item)"
          />
          <div class="min-w-0 flex-1">
            <div class="flex items-center justify-between gap-2">
              <strong class="truncate text-xs font-medium text-[var(--atelier-ink)]">
                {{ item.title }}
              </strong>
              <time class="shrink-0 font-mono text-[10px] text-[var(--atelier-ink-muted)]">
                {{ formatTime(item.created_at) }}
              </time>
            </div>
            <p class="mt-0.5 line-clamp-2 text-[11px] leading-relaxed text-[var(--atelier-ink-secondary)]">
              {{ item.content }}
            </p>
          </div>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { groupWatchAPI, type GroupWatchNotification } from '@/api/groupWatch'
import Icon from '@/components/icons/Icon.vue'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const copy = (z: string, e: string) => (zh.value ? z : e)

const containerRef = ref<HTMLElement | null>(null)
const open = ref(false)
const loading = ref(false)
const unreadCount = ref(0)
const items = ref<GroupWatchNotification[]>([])
let summaryTimer: ReturnType<typeof setInterval> | null = null

async function loadSummary() {
  try {
    const summary = await groupWatchAPI.getNotificationSummary()
    unreadCount.value = summary.unread
  } catch {
    // Non-blocking background poll.
  }
}

async function loadList() {
  loading.value = true
  try {
    items.value = await groupWatchAPI.listNotifications({ limit: 25 })
    unreadCount.value = items.value.filter(i => !i.read_at).length
  } catch {
    // Ignore transient network failures.
  } finally {
    loading.value = false
  }
}

function toggleOpen() {
  open.value = !open.value
  if (open.value) {
    void loadList()
  }
}

async function markOneRead(item: GroupWatchNotification) {
  if (item.read_at) return
  try {
    await groupWatchAPI.markNotificationRead(item.id)
    item.read_at = new Date().toISOString()
    unreadCount.value = Math.max(0, unreadCount.value - 1)
  } catch {
    // Ignore
  }
}

async function markAllRead() {
  try {
    await groupWatchAPI.markAllNotificationsRead()
    const now = new Date().toISOString()
    items.value = items.value.map(i => (i.read_at ? i : { ...i, read_at: now }))
    unreadCount.value = 0
  } catch {
    // Ignore
  }
}

function eventDotClass(item: GroupWatchNotification): string {
  if (item.read_at) return 'bg-[var(--atelier-border-strong)]'
  if (item.event_type === 'status_black') return 'bg-[var(--atelier-err)]'
  if (item.event_type === 'status_green') return 'bg-[var(--atelier-ok)]'
  return 'bg-[var(--atelier-warn)]'
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleTimeString(zh.value ? 'zh-CN' : 'en-US', { hour: '2-digit', minute: '2-digit', hour12: false })
}

function handleDocumentClick(e: MouseEvent) {
  if (!open.value) return
  if (containerRef.value && !containerRef.value.contains(e.target as Node)) {
    open.value = false
  }
}

onMounted(() => {
  void loadSummary()
  summaryTimer = setInterval(() => void loadSummary(), 60_000)
  document.addEventListener('click', handleDocumentClick)
})

onBeforeUnmount(() => {
  if (summaryTimer) clearInterval(summaryTimer)
  document.removeEventListener('click', handleDocumentClick)
})
</script>
