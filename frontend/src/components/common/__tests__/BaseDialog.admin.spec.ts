import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, inject, nextTick, Teleport } from 'vue'
import BaseDialog from '../BaseDialog.vue'
import { adminSurfaceActive } from '@/composables/adminSurface'
import { overlayHostKey } from '@/composables/overlayHost'

const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => { wrappers.splice(0).forEach(w => w.unmount()); document.body.innerHTML = ''; adminSurfaceActive.value = false })
function dialog(props = {}) {
  const wrapper = mount(BaseDialog, { attachTo: document.body, props: { show:true, title:'Account', ...props }, slots: { default:'<input aria-label="Name"><section hidden><button>Hidden</button></section>', footer:'<button id="last">Done</button>' }, global: { stubs: { transition: true } } })
  wrappers.push(wrapper); return wrapper
}
describe('admin editor and drawer interaction', () => {
  it('only applies a drawer on the admin surface', async () => {
    dialog({presentation:'drawer'}); await nextTick()
    expect(document.querySelector('.admin-detail-overlay')).toBeNull()
    adminSurfaceActive.value = true; await nextTick()
    expect(document.querySelector('.admin-detail-overlay')).not.toBeNull()
  })
  it('traps focus both ways and restores the opening control', async () => {
    const opener = document.createElement('button'); document.body.append(opener); opener.focus()
    const w = dialog(); await nextTick()
    const first = document.querySelector<HTMLButtonElement>('[aria-label="Close modal"]')!, last = document.querySelector<HTMLButtonElement>('#last')!
    last.focus(); document.dispatchEvent(new KeyboardEvent('keydown',{key:'Tab',bubbles:true,cancelable:true})); expect(document.activeElement).toBe(first)
    first.focus(); document.dispatchEvent(new KeyboardEvent('keydown',{key:'Tab',shiftKey:true,bubbles:true,cancelable:true})); expect(document.activeElement).toBe(last)
    await w.setProps({show:false}); expect(document.activeElement).toBe(opener)
  })
  it('keeps unsaved input on cancel and only closes after discard', async () => {
    const w = dialog({dirty:true}); await nextTick()
    document.querySelector<HTMLButtonElement>('[aria-label="Close modal"]')!.click(); await nextTick()
    expect(w.emitted('close')).toBeUndefined()
    const confirmation = document.querySelector('[role="alertdialog"]')!
    expect(confirmation).not.toBeNull()
    confirmation.querySelector<HTMLButtonElement>('button')!.click(); await nextTick()
    expect(w.emitted('close')).toBeUndefined(); expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    ;(w.vm as unknown as {requestClose:()=>void}).requestClose(); await nextTick()
    document.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button')[1].click()
    expect(w.emitted('close')).toHaveLength(1)
  })
  it('suspends the editor and its teleported controls while confirming discard', async () => {
    const OverlayControl = defineComponent({
      setup() {
        const host = inject(overlayHostKey)
        return () => h(Teleport, { to: host?.value ?? 'body' }, h('button', { id: 'overlay-control' }))
      }
    })
    const w = mount(BaseDialog, {
      attachTo: document.body,
      props: { show: true, title: 'Account', dirty: true, closeOnClickOutside: true },
      slots: {
        default: () => [h('input', { id: 'editor-field' }), h(OverlayControl)],
        footer: '<button id="cancel-edit">Cancel</button>'
      }
    })
    wrappers.push(w)
    await nextTick()

    const header = document.querySelector('.modal-header')!
    const field = document.querySelector<HTMLInputElement>('#editor-field')!
    const cancel = document.querySelector<HTMLButtonElement>('#cancel-edit')!
    const portal = document.querySelector('#overlay-control')!
    const overlay = document.querySelector<HTMLElement>('.modal-overlay')!
    expect(overlay.contains(portal)).toBe(true)
    expect(portal.closest('.modal-content')).toBeNull()

    cancel.focus()
    const editor = w.vm as unknown as { requestClose: () => void }
    editor.requestClose()
    await nextTick()
    const confirmation = document.querySelector('[role="alertdialog"]')!
    const [keep, discard] = confirmation.querySelectorAll('button')
    expect(header.hasAttribute('inert')).toBe(true)
    expect(field.closest('[inert]')).not.toBeNull()
    expect(getComputedStyle(cancel.parentElement!).display).toBe('none')
    expect(getComputedStyle(portal.parentElement!).display).toBe('none')
    expect(document.activeElement).toBe(keep)
    overlay.click()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, cancelable: true }))
    expect(document.activeElement).toBe(discard)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', cancelable: true }))
    expect(document.activeElement).toBe(keep)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await nextTick()
    expect(w.emitted('close')).toBeUndefined()
    expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    expect(header.hasAttribute('inert')).toBe(false)
    expect(field.closest('[inert]')).toBeNull()
    expect(getComputedStyle(portal.parentElement!).display).not.toBe('none')
    expect(document.activeElement).toBe(cancel)
  })
  it('blocks Escape and close requests during save, and allows successful parent close', async () => {
    const w = dialog({dirty:true,busy:true}); await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape'}))
    ;(w.vm as unknown as {requestClose:()=>void}).requestClose()
    expect(w.emitted('close')).toBeUndefined(); expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    await w.setProps({show:false}); expect(document.querySelector('[role="dialog"]')).toBeNull()
  })
})
