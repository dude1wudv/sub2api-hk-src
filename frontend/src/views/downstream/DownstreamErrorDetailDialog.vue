<template>
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs" role="dialog" aria-modal="true" :aria-label="copy('异常请求详情', 'Error request details')" @click.self="emit('close')">
    <div class="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900">
      <header class="flex items-center justify-between border-b border-slate-200 px-5 py-4 dark:border-slate-800">
        <div>
          <h3 class="text-base font-semibold text-slate-900 dark:text-slate-100">{{ copy('异常请求详情', 'Error request details') }}</h3>
          <p v-if="detail" class="mt-0.5 font-mono text-xs text-slate-500 dark:text-slate-400">{{ formatDateTime(detail.created_at) }}</p>
        </div>
        <button type="button" class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100" :aria-label="copy('关闭', 'Close')" @click="emit('close')">
          <Icon name="x" size="sm" aria-hidden="true" />
        </button>
      </header>

      <div class="flex-1 space-y-4 overflow-y-auto px-5 py-4 text-sm">
        <div v-if="loading" class="py-10 text-center text-slate-500 dark:text-slate-400">{{ copy('加载中…', 'Loading…') }}</div>
        <p v-else-if="error" class="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-300">{{ error }}</p>
        <template v-else-if="detail">
          <dl class="grid grid-cols-2 gap-x-4 gap-y-2.5 rounded-xl border border-slate-200 p-3.5 text-xs sm:grid-cols-3 dark:border-slate-800">
            <div>
              <dt class="text-slate-500 dark:text-slate-400">Request ID</dt>
              <dd class="mt-0.5 break-all font-mono text-slate-900 dark:text-slate-100">{{ detail.request_id || '—' }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('状态码', 'Status code') }}</dt>
              <dd class="mt-0.5 font-mono font-semibold text-rose-600 dark:text-rose-400">{{ detail.status_code }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('分类', 'Category') }}</dt>
              <dd class="mt-0.5 text-slate-800 dark:text-slate-200">{{ categoryLabel }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('模型', 'Model') }}</dt>
              <dd class="mt-0.5 font-mono text-slate-900 dark:text-slate-100">{{ detail.model || '—' }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('接入端点', 'Inbound endpoint') }}</dt>
              <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ detail.inbound_endpoint || '—' }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('耗时', 'Duration') }}</dt>
              <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ detail.duration_ms != null ? `${detail.duration_ms}ms` : '—' }}</dd>
            </div>
            <div>
              <dt class="text-slate-500 dark:text-slate-400">{{ copy('客户端 IP', 'Client IP') }}</dt>
              <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ detail.client_ip || '—' }}</dd>
            </div>
            <div class="col-span-2">
              <dt class="text-slate-500 dark:text-slate-400">User-Agent</dt>
              <dd class="mt-0.5 break-all font-mono text-[11px] text-slate-700 dark:text-slate-300">{{ detail.user_agent || '—' }}</dd>
            </div>
          </dl>

          <div>
            <h4 class="mb-1.5 text-xs font-semibold text-slate-600 dark:text-slate-300">{{ copy('错误摘要', 'Error summary') }}</h4>
            <p class="rounded-xl border border-rose-200 bg-rose-50/70 px-3.5 py-2.5 text-xs text-rose-800 dark:border-rose-900/50 dark:bg-rose-950/30 dark:text-rose-200">
              {{ detail.message || '—' }}
            </p>
          </div>

        </template>
      </div>

      <footer class="flex justify-end border-t border-slate-200 px-5 py-3 dark:border-slate-800">
        <button type="button" class="rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-medium text-white hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white" @click="emit('close')">
          {{ copy('关闭', 'Close') }}
        </button>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
import type { DownstreamErrorRequestDetail } from '@/api/downstream'

const props = defineProps<{
  detail: DownstreamErrorRequestDetail | null
  loading?: boolean
  error?: string
  categoryLabel: string
  zh: boolean
}>()

const emit = defineEmits<{ close: [] }>()
const copy = (zhText: string, enText: string) => (props.zh ? zhText : enText)
const formatDateTime = (iso: string) => {
  const date = new Date(iso)
  return Number.isFinite(date.getTime()) ? date.toLocaleString(props.zh ? 'zh-CN' : 'en-US') : '—'
}
</script>
