<template>
  <div class="docs-code">
    <div class="docs-code-header">
      <div v-if="languages.length > 1" class="docs-code-languages" role="group" :aria-label="label('示例语言', 'Example language')">
        <button v-for="language in languages" :key="language" type="button" :aria-pressed="language === active" @click="emit('language', language)">{{ names[language] }}</button>
      </div>
      <span v-else class="docs-code-label">{{ names[active] }}</span>
      <div class="docs-code-tools">
        <button type="button" :aria-pressed="wrap" :title="label('切换自动换行', 'Toggle wrapping')" :aria-label="label('切换自动换行', 'Toggle wrapping')" @click="wrap = !wrap">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M3 6h18M3 12h15a3 3 0 110 6h-4m0 0l2-2m-2 2l2 2M3 18h7" /></svg>
        </button>
        <button type="button" :aria-label="label('复制代码', 'Copy code')" @click="copy"><Icon :name="copied ? 'check' : 'copy'" /><span>{{ copied ? label('已复制', 'Copied') : label('复制代码', 'Copy code') }}</span></button>
      </div>
    </div>
    <pre :class="{ 'docs-wrap': wrap }"><code><template v-for="(line, index) in lines" :key="index"><span v-for="(token, offset) in line" :key="offset" :data-token="token.kind">{{ token.text }}</span>{{ index < lines.length - 1 ? '\n' : '' }}</template></code></pre>
    <p v-if="copyFailed" class="docs-copy-error" role="status">{{ label('复制失败，请选中代码后手动复制。', 'Copy failed. Select the code to copy it manually.') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import Icon from '../icons/Icon.vue'
import { copyDocsText } from './copyDocsText'
import { tokenizeDocsCode } from './docsHighlight'
import type { DocsLanguage } from './types'

const props = defineProps<{ examples: Partial<Record<DocsLanguage, string>>; locale: string; preferred?: DocsLanguage }>()
const emit = defineEmits<{ language: [value: DocsLanguage] }>()
const names: Record<DocsLanguage, string> = { curl: 'cURL', python: 'Python', node: 'Node.js', json: 'JSON', toml: 'TOML', shell: 'Shell' }
const label = (zh: string, en: string) => props.locale.startsWith('zh') ? zh : en
const languages = computed(() => Object.keys(props.examples) as DocsLanguage[])
const active = computed(() => props.preferred && languages.value.includes(props.preferred) ? props.preferred : languages.value[0])
const code = computed(() => props.examples[active.value] || '')
const lines = computed(() => tokenizeDocsCode(code.value, active.value))
const wrap = ref(false)
const copied = ref(false)
const copyFailed = ref(false)
let resetCopy: ReturnType<typeof setTimeout> | undefined

async function copy() {
  clearTimeout(resetCopy)
  copied.value = await copyDocsText(code.value)
  copyFailed.value = !copied.value
  if (copied.value) resetCopy = setTimeout(() => { copied.value = false }, 2000)
}

watch(code, () => { copied.value = false; copyFailed.value = false })
onUnmounted(() => clearTimeout(resetCopy))
</script>

<style scoped>
.docs-code { margin: 24px 0; overflow: hidden; border: 1px solid var(--docs-code-border); border-radius: 16px; background: var(--docs-code); }
.docs-code-header { display: flex; align-items: center; justify-content: space-between; gap: 4px; min-height: 43px; padding: 0 11px; border-bottom: 1px solid var(--docs-code-border); background: var(--docs-code-bar); }
.docs-code button { border: 0; background: transparent; color: inherit; cursor: pointer; font: inherit; }
.docs-code button:focus-visible { outline: 2px solid var(--docs-link); outline-offset: -2px; }
.docs-code-languages, .docs-code-tools { display: flex; min-width: 0; align-items: center; gap: 3px; color: var(--docs-muted); }
.docs-code-languages { overflow: auto; scrollbar-width: none; }
.docs-code-languages button { padding: 10px 8px; border-bottom: 2px solid transparent; font-size: 12px; white-space: nowrap; }
.docs-code-languages button[aria-pressed='true'] { border-bottom-color: var(--docs-link); color: var(--docs-link); font-weight: 650; }
.docs-code-label { padding: 6px 8px; color: var(--docs-muted); font: 12px ui-monospace, monospace; }
.docs-code-label::before { content: ''; display: inline-block; width: 7px; height: 7px; margin-right: 7px; border-radius: 50%; background: var(--docs-muted); opacity: .35; }
.docs-code-tools { flex: none; }
.docs-code-tools button { display: inline-flex; align-items: center; gap: 5px; min-height: 30px; padding: 4px 6px; border-radius: 6px; font-size: 12px; }
.docs-code-tools button:hover, .docs-code-tools button[aria-pressed='true'] { color: var(--docs-link); background: var(--docs-paper); }
.docs-code-tools svg { width: 14px; height: 14px; }
.docs-code pre { margin: 0; padding: 16px 18px; overflow: auto; color: var(--docs-ink); font: 13px/1.75 ui-monospace, SFMono-Regular, Consolas, monospace; white-space: pre; }
.docs-code code { font: inherit; }
.docs-code pre.docs-wrap { white-space: pre-wrap; overflow-wrap: anywhere; }
.docs-copy-error { margin: 0; padding: 0 18px 10px; color: var(--docs-text); }
[data-token='keyword'], [data-token='flag'] { color: #6b36b3; }
[data-token='string'] { color: #087455; }
[data-token='number'], [data-token='var'] { color: #a4491d; }
[data-token='key'], [data-token='url'] { color: var(--docs-link); }
[data-token='comment'] { color: var(--docs-muted); font-style: italic; }
.docs-dark [data-token='keyword'], .docs-dark [data-token='flag'] { color: #c8a4ff; }
.docs-dark [data-token='string'] { color: #7ce1b7; }
.docs-dark [data-token='number'], .docs-dark [data-token='var'] { color: #ffb69c; }
@media (max-width: 550px) { .docs-code-tools button span { display: none; } }
</style>
