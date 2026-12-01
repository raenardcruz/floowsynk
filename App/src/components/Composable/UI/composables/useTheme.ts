import { computed, ref, readonly } from 'vue'
import type { ThemeMode, ThemeConfig } from '../types'

/**
 * Theme management composable (light mode only)
 */
export function useTheme() {
  const themeMode = ref<ThemeMode>('light')
  const currentTheme = computed(() => 'light' as const)

  // Clear any previously persisted theme preference and enforce light theme
  if (typeof window !== 'undefined' && typeof window.localStorage?.removeItem === 'function') {
    window.localStorage.removeItem('floowsynk-theme')
  }

  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-theme', 'light')
    const metaThemeColor = document.querySelector('meta[name="theme-color"]')
    if (metaThemeColor) {
      metaThemeColor.setAttribute('content', '#F9FAFB')
    }
  }

  // Theme configuration object
  const themeConfig = computed<ThemeConfig>(() => ({
    colors: {
      primary: '#14376B',
      secondary: '#374151',
      success: '#10B981',
      warning: '#FF8F00',
      error: '#EF4444',
      info: '#3AA9B6',
      background: '#F9FAFB',
      surface: '#FFFFFF',
      text: '#111827'
    },
    spacing: {
      xs: '0.25rem',
      sm: '0.5rem',
      md: '1rem',
      lg: '1.5rem',
      xl: '2rem'
    },
    borderRadius: {
      sm: '0.25rem',
      md: '0.375rem',
      lg: '0.5rem',
      full: '9999px'
    },
    shadows: {
      sm: '0 1px 2px 0 rgba(0, 0, 0, 0.05)',
      md: '0 4px 6px -1px rgba(0, 0, 0, 0.1), 0 2px 4px -1px rgba(0, 0, 0, 0.06)',
      lg: '0 10px 15px -3px rgba(0, 0, 0, 0.1), 0 4px 6px -2px rgba(0, 0, 0, 0.05)'
    }
  }))

  return {
    themeMode: readonly(themeMode),
    currentTheme: readonly(currentTheme),
    themeConfig: readonly(themeConfig),
    isDark: computed(() => false),
    isLight: computed(() => true)
  }
}

/**
 * Get CSS custom property value
 */
export function useCSSVar(property: string) {
  const value = ref('')
  
  const updateValue = () => {
    const computedValue = getComputedStyle(document.documentElement)
      .getPropertyValue(property)
      .trim()
    value.value = computedValue
  }
  
  // Update on mount and theme changes
  updateValue()
  
  // Watch for theme changes
  const observer = new MutationObserver((mutations) => {
    mutations.forEach((mutation) => {
      if (mutation.type === 'attributes' && mutation.attributeName === 'data-theme') {
        updateValue()
      }
    })
  })
  
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-theme']
  })
  
  return {
    value: readonly(value),
    update: updateValue
  }
}