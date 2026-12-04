<template>
  <div class="relative flex flex-col gap-1 tabular-nums">
    <!-- 并发槽位（悬停/聚焦加载实时 Top 5 并发用户） -->
    <div
      v-if="runtimeKnown !== false"
      class="relative inline-flex items-center gap-1"
      @mouseenter="onEnter"
      @mouseleave="onLeave"
    >
      <span
        :class="[
          'inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-medium',
          capacityClass(concurrencyUsed, concurrencyMax),
          groupId ? 'cursor-help' : ''
        ]"
        :tabindex="groupId ? 0 : undefined"
        @focus="onEnter"
        @blur="onLeave"
      >
        <svg class="h-2.5 w-2.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
          <path stroke-linecap="round" stroke-linejoin="round" d="M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z" />
        </svg>
        <span class="font-mono">{{ concurrencyUsed }}</span>
        <span class="text-gray-400 dark:text-dark-500">/</span>
        <span class="font-mono">{{ concurrencyMax }}</span>
      </span>

      <div
        v-if="popoverOpen && groupId"
        role="tooltip"
        class="absolute left-0 top-full z-40 mt-1.5 w-64 rounded-lg border border-gray-200 bg-white p-2.5 text-left text-xs shadow-lg dark:border-dark-600 dark:bg-dark-800"
      >
        <div class="mb-1.5 flex items-center justify-between text-[11px] font-medium text-gray-700 dark:text-dark-200">
          <span>{{ zh ? '实时并发 Top 5 用户' : 'Top 5 Concurrent Users' }}</span>
          <span v-if="loadData" class="font-mono text-gray-400">
            {{ loadData.total_inflight }} / {{ loadData.active_user_count }}{{ zh ? '人' : 'u' }}
          </span>
        </div>
        <div v-if="loadingLoad" class="py-1 text-[11px] text-gray-400">
          {{ zh ? '加载中…' : 'Loading…' }}
        </div>
        <div v-else-if="loadError" class="py-1 text-[11px] text-red-500">
          {{ zh ? '加载失败' : 'Failed to load' }}
        </div>
        <div v-else-if="!loadData || loadData.top_users.length === 0" class="py-1 text-[11px] text-gray-400">
          {{ zh ? '当前无进行中请求' : 'No active in-flight requests' }}
        </div>
        <ul v-else class="space-y-1">
          <li
            v-for="u in loadData.top_users"
            :key="u.user_id"
            class="flex items-start justify-between gap-2 text-[11px]"
          >
            <div class="min-w-0 flex-1">
              <div class="truncate font-medium text-gray-800 dark:text-dark-100">
                {{ u.email || `#${u.user_id}` }}
              </div>
              <div v-if="u.models && u.models.length" class="truncate text-[10px] text-gray-400">
                {{ u.models.join(', ') }}
              </div>
            </div>
            <span class="shrink-0 rounded bg-amber-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-amber-800 dark:bg-amber-900/40 dark:text-amber-300">
              {{ u.inflight }}
            </span>
          </li>
        </ul>
      </div>
    </div>

    <!-- 会话数 -->
    <div v-if="sessionsMax > 0 && sessionsTracked !== false" class="flex items-center gap-1">
      <span
        :class="[
          'inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-medium',
          capacityClass(sessionsUsed, sessionsMax)
        ]"
      >
        <svg class="h-2.5 w-2.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
          <path stroke-linecap="round" stroke-linejoin="round" d="M15 19.128a9.38 9.38 0 002.625.372 9.337 9.337 0 004.121-.952 4.125 4.125 0 00-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 018.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0111.964-3.07M12 6.375a3.375 3.375 0 11-6.75 0 3.375 3.375 0 016.75 0zm8.25 2.25a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z" />
        </svg>
        <span class="font-mono">{{ sessionsUsed }}</span>
        <span class="text-gray-400 dark:text-dark-500">/</span>
        <span class="font-mono">{{ sessionsMax }}</span>
      </span>
    </div>

    <!-- RPM -->
    <div v-if="rpmMax > 0 && runtimeKnown !== false" class="flex items-center gap-1">
      <span
        :class="[
          'inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-medium',
          capacityClass(rpmUsed, rpmMax)
        ]"
      >
        <svg class="h-2.5 w-2.5" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" d="M12 6v6h4.5m4.5 0a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z" />
        </svg>
        <span class="font-mono">{{ rpmUsed }}</span>
        <span class="text-gray-400 dark:text-dark-500">/</span>
        <span class="font-mono">{{ rpmMax }}</span>
      </span>
    </div>
    <span class="text-xs text-gray-500">{{ zh ? '近 5 分钟活跃' : 'Active in 5 min' }}: {{ activeUsersKnown ? activeUsers : '—' }}</span>
    <span v-if="runtimeKnown === false" class="text-xs text-gray-500">{{ zh ? '状态不可用' : 'Status unavailable' }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupsAPI, type GroupLoadResponse } from '@/api/admin/groups'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

interface Props {
  groupId?: number
  concurrencyUsed: number
  concurrencyMax: number
  sessionsUsed: number
  sessionsMax: number
  rpmUsed: number
  rpmMax: number
  activeUsers?: number
  activeUsersKnown?: boolean
  sessionsTracked?: boolean
  runtimeKnown?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  concurrencyUsed: 0,
  concurrencyMax: 0,
  sessionsUsed: 0,
  sessionsMax: 0,
  rpmUsed: 0,
  rpmMax: 0
})

const popoverOpen = ref(false)
const loadingLoad = ref(false)
const loadError = ref(false)
const loadData = ref<GroupLoadResponse | null>(null)
let hoverTimer: ReturnType<typeof setTimeout> | null = null
let fetchedAt = 0

function clearTimer() {
  if (hoverTimer) {
    clearTimeout(hoverTimer)
    hoverTimer = null
  }
}

async function fetchLoad() {
  if (!props.groupId) return
  if (Date.now() - fetchedAt < 5000 && loadData.value) return
  loadingLoad.value = true
  loadError.value = false
  try {
    loadData.value = await groupsAPI.getGroupLoad(props.groupId)
    fetchedAt = Date.now()
  } catch {
    loadError.value = true
  } finally {
    loadingLoad.value = false
  }
}

function onEnter() {
  if (!props.groupId) return
  clearTimer()
  hoverTimer = setTimeout(() => {
    popoverOpen.value = true
    void fetchLoad()
  }, 150)
}

function onLeave() {
  clearTimer()
  popoverOpen.value = false
}

onBeforeUnmount(clearTimer)

function capacityClass(used: number, max: number): string {
  if (max > 0 && used >= max) {
    return 'bg-err-50 text-err-700 dark:bg-err-950/40 dark:text-err-300'
  }
  if (used > 0) {
    return 'bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-300'
  }
  return 'bg-gray-100/80 text-gray-600 dark:bg-dark-700/60 dark:text-dark-300'
}
</script>
