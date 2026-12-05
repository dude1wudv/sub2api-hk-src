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

  afterEach(() => vi.restoreAllMocks())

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
