<template>
  <Teleport to="body">
    <dialog ref="dialog" class="portal-dialog" :style="viewportStyle" :class="{ wide }" :aria-labelledby="titleId" tabindex="-1" @cancel.prevent="close" @close="onNativeClose" @keydown.esc.stop @click="onBackdrop">
      <header class="portal-dialog-header">
        <h2 :id="titleId" :tabindex="focusHeading ? -1 : undefined" :autofocus="focusHeading || undefined">{{ title }}</h2>
        <button type="button" class="portal-inline-button" :aria-label="zh ? '关闭' : 'Close'" @click="close">✕</button>
      </header>
      <div class="portal-dialog-body"><slot /></div>
      <footer v-if="$slots.footer" class="portal-dialog-footer"><slot name="footer" /></footer>
    </dialog>
  </Teleport>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, provide, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useScrollLock } from '@/composables/useScrollLock'
import { useVisualViewport } from '@/composables/useVisualViewport'
import { overlayHostKey } from '@/composables/overlayHost'
const props = defineProps<{ open: boolean; title: string; wide?: boolean; focusHeading?: boolean; width?: string }>()
const emit = defineEmits<{ close: [] }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const dialog = ref<HTMLDialogElement | null>(null)
provide(overlayHostKey, dialog)
const titleId = useId()
const modalOpen = ref(false)
useScrollLock(modalOpen)
const viewport = useVisualViewport(() => props.open)
const viewportStyle = computed(() => {
  const rect = viewport.value
  const width = { '--dialog-width': props.width }
  return rect.width > 0 ? { ...width, top: `${rect.top}px`, left: `${rect.left}px`, right: `calc(100% - ${rect.right}px)`, bottom: `calc(100% - ${rect.bottom}px)`, '--visual-height': `${rect.height}px`, '--visual-width': `${rect.width}px` } : width
})
let previousFocus: HTMLElement | null = null
function restoreFocus() {
  if (previousFocus?.isConnected && !previousFocus.closest('[inert]')) previousFocus.focus({ preventScroll: true })
  previousFocus = null
}
function onNativeClose() {
  if (dialog.value?.open) return
  modalOpen.value = false
  restoreFocus()
  if (props.open) emit('close')
}
function close() { emit('close') }
function onBackdrop(event: MouseEvent) {
  if (event.target !== dialog.value || !dialog.value) return
  const rect = dialog.value.getBoundingClientRect()
  if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) close()
}
watch(() => props.open, async (open) => {
  if (!open) {
    dialog.value?.close()
    modalOpen.value = false
    restoreFocus()
    return
  }
  await nextTick()
  if (open !== props.open) return
  if (open && dialog.value && !dialog.value.open) {
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    dialog.value.showModal()
    modalOpen.value = true
  }
}, { immediate: true })
onBeforeUnmount(() => {
  dialog.value?.close()
  modalOpen.value = false
  restoreFocus()
})
</script>
<style scoped>
dialog.portal-dialog {
  --dialog-gutter: 24px;
  --dialog-padding: 16px;
  box-sizing: border-box;
  width: var(--dialog-width, 32rem);
  max-width: calc(var(--visual-width, 100vw) - 48px);
  height: fit-content;
  max-height: calc(var(--visual-height, 100dvh) - 48px);
  margin: auto;
  padding: 0;
  /* Dropdowns teleport into the dialog beside the scrollable body. */
  overflow: visible;
  color: var(--atelier-ink);
  background: var(--atelier-surface);
  border: 1px solid var(--atelier-border-strong);
  border-radius: var(--radius-overlay);
  box-shadow: var(--atelier-shadow-md);
  font-family: var(--font-sans);
  opacity: 0;
  transition: opacity var(--motion-overlay, 260ms), display var(--motion-overlay, 260ms) allow-discrete, overlay var(--motion-overlay, 260ms) allow-discrete;
}
dialog.portal-dialog.wide { width: 64rem; }
dialog.portal-dialog[open] { opacity: 1; display: flex; flex-direction: column; }
dialog.portal-dialog::backdrop {
  background: rgb(0 0 0 / 0.4);
  opacity: 0;
  transition: opacity var(--motion-overlay, 260ms), display var(--motion-overlay, 260ms) allow-discrete, overlay var(--motion-overlay, 260ms) allow-discrete;
}
@supports ((backdrop-filter: blur(4px)) or (-webkit-backdrop-filter: blur(4px))) {
  dialog.portal-dialog::backdrop {
    background: var(--atelier-scrim, rgb(20 23 31 / 0.24));
    -webkit-backdrop-filter: blur(4px);
    backdrop-filter: blur(4px);
  }
}
dialog.portal-dialog[open]::backdrop { opacity: 1; }

.portal-dialog-header, .portal-dialog-body, .portal-dialog-footer {
  padding: var(--dialog-padding) var(--dialog-gutter);
}
.portal-dialog-header, .portal-dialog-footer { flex-shrink: 0; min-width: 0; }
.portal-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  background: var(--atelier-header-band);
  border-bottom: 1px solid var(--atelier-border);
  border-radius: var(--radius-overlay) var(--radius-overlay) 0 0;
}
.portal-dialog-header h2 {
  min-width: 0;
  overflow-wrap: anywhere;
  font: 600 1.125rem/1.4 var(--font-sans);
}
.portal-dialog-header h2[autofocus]:focus { outline: none; }
.portal-dialog-header > button {
  flex-shrink: 0;
  display: grid;
  place-items: center;
  min-width: 32px;
  min-height: 32px;
  border-radius: var(--radius-control);
  color: var(--atelier-ink-secondary);
}
.portal-dialog-header > button:hover { background: var(--atelier-hover); }
.portal-dialog-header > button:focus-visible { outline: 2px solid var(--atelier-focus); }
.portal-dialog-body { min-width: 0; min-height: 0; overflow-y: auto; overscroll-behavior: contain; overflow-wrap: anywhere; }
.portal-dialog-footer { border-top: 1px solid var(--atelier-border); }
.portal-dialog-footer, .portal-dialog-footer :deep(.portal-dialog-actions) {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

@starting-style {
  dialog.portal-dialog[open] { opacity: 0; }
  dialog.portal-dialog[open]::backdrop { opacity: 0; }
}
@media (max-width: 767px), (max-width: 1023px) and (max-height: 500px) and (pointer: coarse) {
  dialog.portal-dialog {
    --dialog-gutter: 16px;
    --dialog-padding: 12px;
    max-width: calc(var(--visual-width, 100vw) - 24px);
    max-height: calc(var(--visual-height, 100dvh) - 24px);
  }
  dialog.portal-dialog.wide {
    width: var(--visual-width, 100vw);
    max-width: var(--visual-width, 100vw);
    height: var(--visual-height, 100dvh);
    max-height: var(--visual-height, 100dvh);
    padding: env(safe-area-inset-top, 0px) env(safe-area-inset-right, 0px) env(safe-area-inset-bottom, 0px) env(safe-area-inset-left, 0px);
    border: 0;
    border-radius: 0;
  }
  dialog.portal-dialog.wide .portal-dialog-body { flex: 1; }
  .portal-dialog-header > button { min-width: 44px; min-height: 44px; }
  dialog.portal-dialog :deep(input:not([type='checkbox']):not([type='radio'])), dialog.portal-dialog :deep(select), dialog.portal-dialog :deep(textarea) { font-size: 16px; }
  dialog.portal-dialog :deep(.portal-dialog-actions button) { min-height: 44px; }
}
@media (prefers-reduced-motion: reduce) {
  dialog.portal-dialog, dialog.portal-dialog::backdrop { transition: none; }
}
</style>
