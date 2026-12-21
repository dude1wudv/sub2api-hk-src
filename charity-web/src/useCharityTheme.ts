import { onMounted, ref } from 'vue'

type Theme = 'light' | 'dark'

const THEME_STORAGE_KEY = 'charity_kc_theme'

export function useCharityTheme() {
  const theme = ref<Theme>('light')

  function applyTheme(next: Theme) {
    theme.value = next
    document.documentElement.dataset.theme = next
    const meta = document.querySelector('meta[name="theme-color"]')
    if (meta) {
      meta.setAttribute('content', next === 'dark' ? '#17130e' : '#efe9dc')
    }
  }

  onMounted(() => {
    let saved: string | null = null
    try {
      saved = window.localStorage.getItem(THEME_STORAGE_KEY)
    } catch {
      // Keep canonical Bone Paper light theme when storage is unavailable.
    }
    applyTheme(saved === 'dark' ? 'dark' : 'light')
  })

  function toggleTheme() {
    applyTheme(theme.value === 'dark' ? 'light' : 'dark')
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme.value)
    } catch {
      // Keep the selected theme for the current page.
    }
  }

  return { theme, toggleTheme }
}
