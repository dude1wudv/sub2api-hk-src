import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import TicketsView from '../TicketsView.vue'

const mocks = vi.hoisted(() => {
  const client = {
    count: vi.fn(), list: vi.fn(), detail: vi.fn(), markRead: vi.fn(),
    create: vi.fn(), reply: vi.fn(), setStatus: vi.fn(), image: vi.fn(),
  }
  return { client, ticketApi: vi.fn(() => client) }
})

vi.mock('@/api/tickets', () => ({
  TICKET_UNREAD_CHANGED: 'support-ticket-unread-changed',
  TICKET_MAX_IMAGE_BYTES: 3 * 1024 * 1024,
  ticketApi: mocks.ticketApi,
}))

const ticket = {
  id: 7, user_id: 11, subject: 'Account question', status: 'open',
  unread: true, latest_event: 19, updated_at: '2026-12-05T09:30:00Z',
}

async function render(path: string, admin = false) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/tickets', component: TicketsView },
      { path: '/admin/tickets', component: TicketsView, props: { admin: true } },
    ],
  })
  await router.push(path)
  await router.isReady()
  const i18n = createI18n({ legacy: false, locale: 'en' })
  const view = mount(TicketsView, { props: { admin }, global: { plugins: [router, i18n] } })
  await flushPromises()
  return { view, router }
}

describe('support tickets', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    mocks.client.count.mockResolvedValue(1)
    mocks.client.list.mockResolvedValue({ items: [{ ...ticket }], has_more: false })
    mocks.client.detail.mockResolvedValue({
      ticket: { ...ticket },
      messages: [{
        id: 19, staff: true, kind: 'message', body: '<script>no markup</script>', has_image: true,
        created_at: ticket.updated_at,
      }],
    })
    mocks.client.markRead.mockResolvedValue(undefined)
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('marks only the rendered conversation event read and displays replies as text', async () => {
    const { view } = await render('/tickets?ticket=7')
    expect(mocks.ticketApi).toHaveBeenCalledWith(false)
    expect(mocks.client.markRead).toHaveBeenCalledWith(7, 19)
    expect(view.text()).toContain('<script>no markup</script>')
    expect(view.find('script').exists()).toBe(false)
    expect(view.text()).toContain('View image')
    expect(mocks.client.image).not.toHaveBeenCalled()
    view.unmount()
  })

  it('keeps the draft on a reply error so it can be retried', async () => {
    mocks.client.reply.mockRejectedValueOnce({ reason: 'TICKET_IMAGE_SIZE' })
    const { view } = await render('/tickets?ticket=7')
    await view.get('textarea').setValue('Please have another look')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.client.reply).toHaveBeenCalledWith(7, expect.objectContaining({ body: 'Please have another look' }))
    expect(view.get('[role="alert"]').text()).toContain('exceeds the size limit')
    expect(view.get('textarea').element.value).toBe('Please have another look')
    view.unmount()
  })

  it.each([false, true])('keeps list navigation and the reply draft through close and reopen (admin=%s)', async (admin) => {
    let status = 'open'
    const initialDetail = await mocks.client.detail()
    mocks.client.detail.mockImplementation(async () => ({ ...initialDetail, ticket: { ...ticket, status } }))
    mocks.client.setStatus.mockImplementation(async (_id, next) => { status = next })
    const { view, router } = await render(admin ? '/admin/tickets' : '/tickets', admin)
    const button = (label: string) => view.findAll('button').find(item => item.text() === label)!
    await view.get('button[data-ticket-id="7"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.ticket).toBe('7')
    await view.get('textarea').setValue('Draft to keep')
    await button('Close ticket').trigger('click')
    await flushPromises()
    expect(mocks.client.setStatus).toHaveBeenCalledWith(7, 'closed')
    expect(view.get<HTMLFormElement>('form').element.style.display).toBe('none')
    expect(view.text()).toContain('This ticket is closed.')
    await button('Reopen').trigger('click')
    await flushPromises()
    expect(mocks.client.setStatus).toHaveBeenCalledWith(7, 'open')
    expect(view.get<HTMLFormElement>('form').element.style.display).not.toBe('none')
    expect(view.get('textarea').element.value).toBe('Draft to keep')
    await button('Back to tickets').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.ticket).toBeUndefined()
    expect(view.get('button[data-ticket-id="7"]').attributes('aria-current')).toBeUndefined()
    view.unmount()
  })

  it('shows a chosen draft attachment and lets it be removed before sending', async () => {
    const createUrl = vi.fn(() => 'blob:preview')
    const revokeUrl = vi.fn()
    vi.stubGlobal('URL', Object.assign(class extends URL {}, { createObjectURL: createUrl, revokeObjectURL: revokeUrl }))
    const { view } = await render('/tickets?ticket=7')
    const input = view.get<HTMLInputElement>('input[type=file]')
    Object.defineProperty(input.element, 'files', { value: [new File(['synthetic'], 'screen.png', { type: 'image/png' })] })
    await input.trigger('change')
    expect(view.get('img[alt="Image to upload"]').attributes('src')).toBe('blob:preview')
    expect(view.text()).toContain('screen.png')
    await view.findAll('button').find(button => button.text() === 'Remove image')!.trigger('click')
    expect(view.find('img[alt="Image to upload"]').exists()).toBe(false)
    expect(createUrl).toHaveBeenCalledOnce()
    expect(revokeUrl).toHaveBeenCalledWith('blob:preview')
    view.unmount()
  })

  it('pastes or drops one image while leaving plain text paste alone', async () => {
    vi.stubGlobal('URL', { createObjectURL: () => 'blob:draft', revokeObjectURL: vi.fn() })
    const { view } = await render('/tickets?ticket=7')
    const file = new File(['png'], 'screen.png', { type: 'image/png' })
    const textPaste = new Event('paste', { bubbles: true, cancelable: true })
    view.get('textarea').element.dispatchEvent(textPaste)
    expect(textPaste.defaultPrevented).toBe(false)
    await view.get('textarea').trigger('paste', { clipboardData: { files: [file] } })
    expect(view.get('figcaption').text()).toBe('screen.png')
    await view.get('form').trigger('drop', { dataTransfer: { files: [file, file] } })
    expect(view.get('[role="alert"]').text()).toContain('one image')
    expect(view.get('figcaption').text()).toBe('screen.png')
    const replacement = new File(['jpeg'], 'new.jpg', { type: 'image/jpeg' })
    await view.get('form').trigger('drop', { dataTransfer: { files: [replacement] } })
    await view.get('form').trigger('submit')
    expect(mocks.client.reply).toHaveBeenCalledWith(7, expect.objectContaining({ image: replacement }))
    view.unmount()
  })

  it('loads a protected attachment with the admin client and previews the original in place', async () => {
    const revoker = vi.fn()
    vi.stubGlobal('URL', Object.assign(class extends URL {}, {
      createObjectURL: () => 'blob:attachment', revokeObjectURL: revoker,
    }))
    mocks.client.image.mockResolvedValue(new Blob(['synthetic'], { type: 'image/png' }))
    const { view } = await render('/admin/tickets?ticket=7', true)
    await view.findAll('button').find(button => button.text() === 'View image')!.trigger('click')
    await flushPromises()
    expect(mocks.client.image).toHaveBeenCalledWith(7, 19, expect.any(AbortSignal))
    await view.get('[aria-label="Preview image"]').trigger('click')
    await flushPromises()
    const dialog = document.querySelector('dialog[open]')!
    expect(dialog.querySelector('a[download]')?.getAttribute('href')).toBe('blob:attachment')
    dialog.dispatchEvent(new Event('cancel', { cancelable: true }))
    await flushPromises()
    expect(document.querySelector('dialog[open]')).toBeNull()
    expect(view.get('img[alt="Ticket image attachment"]').attributes('src')).toBe('blob:attachment')
    view.unmount()
    expect(revoker).toHaveBeenCalledWith('blob:attachment')
  })

  it('starts admin tickets for an explicit user and opens the resulting conversation', async () => {
    mocks.client.create.mockResolvedValueOnce(7)
    const { view, router } = await render('/admin/tickets', true)
    expect(mocks.ticketApi).toHaveBeenCalledWith(true)
    await view.findAll('button').find(button => button.text() === 'New ticket')!.trigger('click')
    await view.get('input[inputmode="numeric"]').setValue('11')
    await view.get('input[maxlength="120"]').setValue('Account question')
    await view.get('textarea').setValue('How can we help?')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.client.create).toHaveBeenCalledWith(expect.objectContaining({
      userId: '11', subject: 'Account question', body: 'How can we help?',
    }))
    expect(router.currentRoute.value.query.ticket).toBe('7')
    expect(view.text()).toContain('User #11')
    view.unmount()
  })
})
