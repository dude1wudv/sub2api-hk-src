<template>
  <div class="rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-canvas)] p-2.5 text-xs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="min-w-0">
        <span class="font-medium text-[var(--atelier-ink-secondary)]">
          {{ zh ? '当前 IP：' : 'Current IP: ' }}
        </span>
        <span v-if="loading" class="text-[var(--atelier-ink-muted)]">
          {{ zh ? '检测中…' : 'Detecting…' }}
        </span>
        <template v-else-if="assist?.current_ip">
          <code class="font-mono font-semibold text-[var(--atelier-ink)]">{{ assist.current_ip }}</code>
          <span v-if="geoLabel(assist.current_geo)" class="ml-1.5 text-[var(--atelier-ink-muted)]">
            {{ geoLabel(assist.current_geo) }}
          </span>
        </template>
        <span v-else class="text-[var(--atelier-ink-muted)]">
          {{ zh ? '未获取到当前 IP' : 'Unavailable' }}
        </span>
      </div>

      <div class="flex items-center gap-1.5">
        <button
          v-if="assist?.current_ip"
          type="button"
          class="rounded-md border border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] px-2 py-1 text-[11px] font-medium text-[var(--atelier-ink)] transition-colors hover:bg-[var(--atelier-hover)]"
          @click="addIp(assist.current_ip)"
        >
          {{ zh ? '+ 填入当前 IP' : '+ Add current IP' }}
        </button>
        <button
          type="button"
          class="rounded-md px-1.5 py-1 text-[11px] text-[var(--atelier-ink-muted)] hover:text-[var(--atelier-ink)]"
          :disabled="loading"
          @click="load"
        >
          {{ zh ? '刷新' : 'Refresh' }}
        </button>
      </div>
    </div>

    <div v-if="assist?.recent_ips?.length" class="mt-2 border-t border-[var(--atelier-border)] pt-2">
      <div class="mb-1 text-[11px] text-[var(--atelier-ink-muted)]">
        {{ zh ? '近期常用 IP（点击追加）：' : 'Recent IPs (click to append):' }}
      </div>
      <div class="flex flex-wrap gap-1.5">
        <button
          v-for="item in assist.recent_ips"
          :key="item.ip"
          type="button"
          class="inline-flex items-center gap-1 rounded-md border border-[var(--atelier-border)] bg-[var(--atelier-surface)] px-2 py-0.5 font-mono text-[11px] text-[var(--atelier-ink)] transition-colors hover:border-[var(--atelier-border-strong)] hover:bg-[var(--atelier-hover)]"
          @click="addIp(item.ip)"
        >
          <span>{{ item.ip }}</span>
          <span v-if="geoLabel(item.geo)" class="font-sans text-[10px] text-[var(--atelier-ink-muted)]">
            {{ geoLabel(item.geo) }}
          </span>
          <span class="font-sans text-[10px] text-[var(--atelier-ink-muted)]">×{{ item.count }}</span>
        </button>
      </div>
    </div>

    <p v-if="feedback" class="mt-1.5 text-[11px] text-emerald-600 dark:text-emerald-400">
      {{ feedback }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getIpWhitelistAssist, type IpGeoInfo, type IpWhitelistAssistResponse } from '@/api/user'
import { appendIPEntry } from '@/utils/ipWhitelist'

const props = defineProps<{
  modelValue: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

const loading = ref(false)
const assist = ref<IpWhitelistAssistResponse | null>(null)
const feedback = ref('')
let feedbackTimer: ReturnType<typeof setTimeout> | null = null

function geoLabel(geo?: IpGeoInfo): string {
  if (!geo) return ''
  if (geo.label) return geo.label
  return [geo.country, geo.region, geo.city].filter(Boolean).join(' · ')
}

function showFeedback(msg: string) {
  feedback.value = msg
  if (feedbackTimer) clearTimeout(feedbackTimer)
  feedbackTimer = setTimeout(() => {
    feedback.value = ''
  }, 3000)
}

function addIp(ip: string) {
  const res = appendIPEntry(props.modelValue, ip)
  if (!res.duplicate) {
    emit('update:modelValue', res.value)
    showFeedback(zh.value ? `已追加 ${ip}` : `Appended ${ip}`)
  } else {
    showFeedback(zh.value ? `${ip} 已在白名单中` : `${ip} is already in allowlist`)
  }
}

async function load() {
  loading.value = true
  try {
    assist.value = await getIpWhitelistAssist()
  } catch {
    assist.value = null
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>
