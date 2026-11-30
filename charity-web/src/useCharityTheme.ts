import { onMounted, ref } from 'vue'

type Theme = 'light' | 'dark'

export function useCharityTheme() {
  const theme = ref<Theme>('light')

  function applyTheme(next: Theme) {
    theme.value = next
    document.documentElement.dataset.theme = next
  }

  onMounted(() => {
    let saved: string | null = null
    try {
      saved = window.localStorage.getItem('charity_theme')
    } catch {
      // The site can still use the system theme when storage is unavailable.
    }
    applyTheme(saved === 'dark' || saved === 'light'
      ? saved
      : window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
  })

  function toggleTheme() {
    applyTheme(theme.value === 'dark' ? 'light' : 'dark')
    try {
      window.localStorage.setItem('charity_theme', theme.value)
    } catch {
      // Keep the selected theme for the current page.
    }
  }

  return { theme, toggleTheme }
}
