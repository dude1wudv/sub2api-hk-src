<template>
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs" role="dialog" aria-modal="true" :aria-label="copy('请求详情', 'Request details')" @click.self="emit('close')">
    <div class="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900">
      <header class="flex items-center justify-between border-b border-slate-200 px-5 py-4 dark:border-slate-800">
        <div>
          <h3 class="text-base font-semibold text-slate-900 dark:text-slate-100">{{ copy('请求详情', 'Request details') }}</h3>
          <p v-if="log" class="mt-0.5 font-mono text-xs text-slate-500 dark:text-slate-400">{{ formatDateTime(log.created_at) }}</p>
        </div>
        <button type="button" class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100" :aria-label="copy('关闭', 'Close')" @click="emit('close')">
          <Icon name="x" size="sm" aria-hidden="true" />
        </button>
      </header>

      <div class="flex-1 space-y-5 overflow-y-auto px-5 py-4 text-sm">
        <div v-if="loading" class="py-10 text-center text-slate-500 dark:text-slate-400">{{ copy('加载中…', 'Loading…') }}</div>
        <p v-else-if="error" class="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-300">{{ error }}</p>
        <template v-else-if="log">
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 dark:border-slate-800 dark:bg-slate-800/60">
            <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Request ID</span>
            <div class="flex items-center gap-2">
              <code class="font-mono text-xs text-slate-900 dark:text-slate-100">{{ log.request_id || '—' }}</code>
              <button v-if="log.request_id" type="button" class="rounded-md border border-slate-300 px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-white dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-700" @click="copyRequestId">
                {{ copied ? copy('已复制', 'Copied') : copy('复制', 'Copy') }}
              </button>
            </div>
          </div>

          <section>
            <h4 class="mb-2.5 text-xs font-semibold tracking-wider text-slate-500 uppercase dark:text-slate-400">{{ copy('请求信息', 'Request info') }}</h4>
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2.5 rounded-xl border border-slate-200 p-3.5 text-xs sm:grid-cols-3 dark:border-slate-800">
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('模型', 'Model') }}</dt>
                <dd class="mt-0.5 font-mono font-medium text-slate-900 dark:text-slate-100">{{ log.model || '—' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('接入端点', 'Inbound endpoint') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ log.inbound_endpoint || '—' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('请求方式', 'Type') }}</dt>
                <dd class="mt-0.5 font-medium text-slate-800 dark:text-slate-200">{{ formatRequestType(log) }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('计费模式', 'Billing mode') }}</dt>
                <dd class="mt-0.5 text-slate-800 dark:text-slate-200">{{ log.billing_mode || 'token' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('服务等级 / 思考', 'Tier / Reasoning') }}</dt>
                <dd class="mt-0.5 text-slate-800 dark:text-slate-200">{{ [log.service_tier, log.reasoning_effort].filter(Boolean).join(' · ') || '—' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('原生压缩 / 长上下文', 'Compaction / Long ctx') }}</dt>
                <dd class="mt-0.5 text-slate-800 dark:text-slate-200">
                  {{ log.native_compaction_v2 ? copy('压缩', 'Compaction') : '—' }} / {{ log.long_context_billing_applied ? copy('长上下文', 'Long ctx') : '—' }}
                </dd>
              </div>
            </dl>
          </section>

          <section>
            <h4 class="mb-2.5 text-xs font-semibold tracking-wider text-slate-500 uppercase dark:text-slate-400">{{ copy('Token 与缓存命中', 'Tokens & cache') }}</h4>
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2.5 rounded-xl border border-slate-200 p-3.5 text-xs sm:grid-cols-3 dark:border-slate-800">
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('输入 Token', 'Input tokens') }}</dt>
                <dd class="mt-0.5 font-mono font-medium text-slate-900 dark:text-slate-100">{{ log.input_tokens.toLocaleString() }}{{ log.input_tokens_estimated ? ' *' : '' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('输出 Token', 'Output tokens') }}</dt>
                <dd class="mt-0.5 font-mono font-medium text-slate-900 dark:text-slate-100">{{ log.output_tokens.toLocaleString() }}{{ log.output_tokens_estimated ? ' *' : '' }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('缓存读取', 'Cache read') }}</dt>
                <dd class="mt-0.5 font-mono font-medium text-emerald-700 dark:text-emerald-400">{{ log.cache_read_tokens.toLocaleString() }} ({{ cacheHitRate }}%)</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('缓存创建', 'Cache creation') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ log.cache_creation_tokens.toLocaleString() }}</dd>
              </div>
              <div v-if="log.cache_creation_5m_tokens || log.cache_creation_1h_tokens">
                <dt class="text-slate-500 dark:text-slate-400">5m / 1h Cache</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ log.cache_creation_5m_tokens.toLocaleString() }} / {{ log.cache_creation_1h_tokens.toLocaleString() }}</dd>
              </div>
              <div v-if="log.image_count > 0 || log.image_input_tokens || log.image_output_tokens">
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('图像', 'Images') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ log.image_count }} ({{ log.image_output_size || log.image_size || '—' }})</dd>
              </div>
              <div v-if="log.video_count > 0">
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('视频', 'Videos') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ log.video_count }} ({{ log.video_resolution || '—' }}, {{ log.video_duration_seconds || 0 }}s)</dd>
              </div>
            </dl>
          </section>

          <section>
            <h4 class="mb-2.5 text-xs font-semibold tracking-wider text-slate-500 uppercase dark:text-slate-400">{{ copy('费用明细', 'Cost breakdown') }}</h4>
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2.5 rounded-xl border border-slate-200 p-3.5 text-xs sm:grid-cols-3 dark:border-slate-800">
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('本次总消费', 'Total cost') }}</dt>
                <dd class="mt-0.5 font-mono text-sm font-semibold text-slate-900 dark:text-slate-100">{{ money(log.cost) }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('输入费用', 'Input cost') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ money(log.input_cost) }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('输出费用', 'Output cost') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ money(log.output_cost) }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('缓存写入费用', 'Cache create cost') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ money(log.cache_creation_cost) }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('缓存命中费用', 'Cache read cost') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ money(log.cache_read_cost) }}</dd>
              </div>
              <div v-if="log.image_input_cost || log.image_output_cost">
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('图像费用', 'Image cost') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-800 dark:text-slate-200">{{ money(log.image_input_cost + log.image_output_cost) }}</dd>
              </div>
            </dl>
          </section>

          <section>
            <h4 class="mb-2.5 text-xs font-semibold tracking-wider text-slate-500 uppercase dark:text-slate-400">{{ copy('性能与客户端', 'Performance & client') }}</h4>
            <dl class="grid grid-cols-1 gap-2.5 rounded-xl border border-slate-200 p-3.5 text-xs sm:grid-cols-3 dark:border-slate-800">
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('首字 / 总耗时', 'TTFT / Duration') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-900 dark:text-slate-100">
                  {{ log.first_token_ms != null ? `${log.first_token_ms}ms` : '—' }} / {{ log.duration_ms != null ? `${(log.duration_ms / 1000).toFixed(2)}s` : '—' }}
                </dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('生成速度', 'Output TPS') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-900 dark:text-slate-100">{{ outputTps }}</dd>
              </div>
              <div>
                <dt class="text-slate-500 dark:text-slate-400">{{ copy('客户端 IP', 'Client IP') }}</dt>
                <dd class="mt-0.5 font-mono text-slate-900 dark:text-slate-100">{{ log.ip_address || '—' }}</dd>
              </div>
              <div class="sm:col-span-3">
                <dt class="text-slate-500 dark:text-slate-400">User-Agent</dt>
                <dd class="mt-0.5 break-all font-mono text-[11px] text-slate-700 dark:text-slate-300">{{ log.user_agent || '—' }}</dd>
              </div>
            </dl>
          </section>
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
import { computed, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import type { DownstreamUsageLog } from '@/api/downstream'

const props = defineProps<{
  log: DownstreamUsageLog | null
  loading?: boolean
  error?: string
  zh: boolean
}>()

const emit = defineEmits<{ close: [] }>()
const copy = (zhText: string, enText: string) => (props.zh ? zhText : enText)
const copied = ref(false)

const money = (value: number) => `$${Number.isFinite(value) ? value.toFixed(6) : '0.000000'}`
const formatDateTime = (iso: string) => {
  const date = new Date(iso)
  return Number.isFinite(date.getTime()) ? date.toLocaleString(props.zh ? 'zh-CN' : 'en-US') : '—'
}

const cacheHitRate = computed(() => {
  const log = props.log
  if (!log) return '0.0'
  const denom = log.input_tokens + log.cache_read_tokens
  if (denom <= 0) return '0.0'
  return ((log.cache_read_tokens / denom) * 100).toFixed(1)
})

const outputTps = computed(() => {
  const log = props.log
  if (!log || !log.output_tokens || !log.duration_ms || log.duration_ms <= 0) return '—'
  const sec = log.duration_ms / 1000
  return `${(log.output_tokens / sec).toFixed(1)} tok/s`
})

function formatRequestType(log: DownstreamUsageLog): string {
  if (log.openai_ws_mode) return 'WebSocket'
  if (log.request_type === 'live') return copy('实时', 'Live')
  if (log.request_type === 'cyber') return copy('安全策略拦截', 'Blocked by security policy')
  if (log.request_type === 'ws_v2') return 'WebSocket'
  return log.stream || log.request_type === 'stream' ? copy('流式', 'Stream') : copy('同步', 'Sync')
}

async function copyRequestId() {
  if (!props.log?.request_id) return
  try {
    await navigator.clipboard.writeText(props.log.request_id)
    copied.value = true
    window.setTimeout(() => { copied.value = false }, 1500)
  } catch {
    // ignore clipboard restrictions
  }
}
</script>
