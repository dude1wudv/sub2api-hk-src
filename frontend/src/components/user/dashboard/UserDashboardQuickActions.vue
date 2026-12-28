<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import InkSurface from '@/components/common/InkSurface.vue'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { sanitizeUrl } from '@/utils/url'
const router = useRouter()
const { locale } = useI18n()
const tx = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const app = useAppStore()
const { copied, copyToClipboard } = useClipboard()
const { openAIBase } = usePatrickApiBase()
const docUrl = computed(() => sanitizeUrl(app.docUrl))
</script>

<template>
  <aside class="workspace-launchpad">
    <header><h2>{{ tx('快捷操作', 'Quick actions') }}</h2></header>
    <div class="workspace-action-grid">
      <InkSurface as="button" interactive type="button" class="workspace-action-card workspace-action-primary" @click="router.push('/keys?create=1')"><span class="workspace-action-icon"><Icon name="plus" /></span><span class="workspace-action-copy"><strong>{{ tx('创建 API 密钥', 'Create an API key') }}</strong></span><Icon name="arrowRight" size="sm" /></InkSurface>
      <InkSurface as="button" interactive type="button" class="workspace-action-card" @click="copyToClipboard(openAIBase)"><span class="workspace-action-icon"><Icon :name="copied ? 'check' : 'copy'" /></span><span class="workspace-action-copy"><strong aria-live="polite">{{ copied ? tx('接口地址已复制', 'Endpoint copied') : tx('复制接口地址', 'Copy API endpoint') }}</strong><small class="workspace-endpoint" :title="openAIBase">{{ openAIBase }}</small></span><Icon name="arrowRight" size="sm" /></InkSurface>
      <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="workspace-action-card"><span class="workspace-action-icon"><Icon name="book" /></span><span class="workspace-action-copy"><strong>{{ tx('接入文档', 'Documentation') }}</strong></span><Icon name="externalLink" size="sm" /></a>
      <button v-else type="button" class="workspace-action-card" @click="router.push('/keys?guide=1')"><span class="workspace-action-icon"><Icon name="book" /></span><span class="workspace-action-copy"><strong>{{ tx('接入指南', 'Quick start') }}</strong></span><Icon name="arrowRight" size="sm" /></button>
    </div>
  </aside>
</template>

<style scoped>
.workspace-launchpad {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: var(--atelier-shadow-xs);
}

.workspace-launchpad header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.workspace-launchpad h2 {
  margin: 0;
  color: var(--atelier-ink);
  font-size: 15px;
  font-weight: 650;
}

.workspace-action-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.workspace-action-card {
  display: grid;
  min-width: 0;
  min-height: 62px;
  grid-template-columns: 34px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 11px 12px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-control);
  background: color-mix(in srgb, var(--atelier-subtle) 42%, var(--atelier-surface));
  color: var(--atelier-ink);
  text-align: left;
  text-decoration: none;
  transition: background-color var(--motion-fast), border-color var(--motion-fast), transform var(--motion-fast);
}

.workspace-action-card:hover {
  border-color: var(--atelier-border-strong);
  background: var(--atelier-hover);
}

.workspace-action-card:active { transform: translateY(1px); }

.workspace-action-primary {
  border-color: color-mix(in srgb, var(--atelier-accent) 40%, var(--atelier-border));
  background: var(--atelier-accent-soft);
}

.workspace-action-primary:hover {
  border-color: var(--atelier-accent);
  background: color-mix(in srgb, var(--atelier-accent-soft) 78%, var(--atelier-surface));
}

.workspace-action-icon {
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border: 1px solid var(--atelier-border-subtle);
  border-radius: 10px;
  background: var(--atelier-surface);
  color: var(--atelier-accent-text);
}

.workspace-action-primary .workspace-action-icon {
  border-color: color-mix(in srgb, var(--atelier-accent) 30%, var(--atelier-border));
  background: var(--atelier-accent);
  color: var(--atelier-accent-ink);
}

.workspace-action-copy {
  display: grid;
  min-width: 0;
  gap: 3px;
}

.workspace-action-copy strong {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--atelier-ink);
  font-size: 13px;
  font-weight: 620;
  line-height: 1.35;
}

.workspace-action-copy small {
  min-width: 0;
  overflow: hidden;
  color: var(--atelier-ink-muted);
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1.3;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-action-card > :last-child { flex: none; color: var(--atelier-ink-muted); }
.workspace-action-card:hover > :last-child { color: var(--atelier-accent-text); }

@media (max-width: 560px) {
  .workspace-launchpad { padding: 14px; }
  .workspace-action-grid { grid-template-columns: 1fr; }
  .workspace-action-card { min-height: 58px; }
}

@media (prefers-reduced-motion: reduce) {
  .workspace-action-card { transition: none; }
}
</style>
