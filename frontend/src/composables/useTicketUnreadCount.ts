import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getTicketUnreadCount, TICKET_UNREAD_CHANGED } from '@/api/tickets'

export function useTicketUnreadCount(userId: () => number | undefined, admin = false) {
  const unread = ref(0)
  let request: AbortController | undefined

  async function refresh() {
    request?.abort()
    if (!userId()) return
    const current = new AbortController()
    request = current
    try {
      const count = await getTicketUnreadCount(admin, current.signal)
      if (!current.signal.aborted) unread.value = count
    } catch {
      if (!current.signal.aborted) unread.value = 0
    }
  }

  watch(userId, () => {
    unread.value = 0
    void refresh()
  }, { immediate: true })
  onMounted(() => {
    window.addEventListener('focus', refresh)
    window.addEventListener(TICKET_UNREAD_CHANGED, refresh)
  })
  onBeforeUnmount(() => {
    request?.abort()
    window.removeEventListener('focus', refresh)
    window.removeEventListener(TICKET_UNREAD_CHANGED, refresh)
  })
  return unread
}
