export type Theme = 'harbour' | 'graphite' | 'pine'

/** bg is --bg of theme.css, for the bar of the browser. */
export const THEMES: { id: Theme; name: string; bg: string }[] = [
  { id: 'harbour', name: 'Harbour', bg: '#19212b' },
  { id: 'graphite', name: 'Graphite', bg: '#201f1e' },
  { id: 'pine', name: 'Pine', bg: '#1b211e' },
]

const KEY = 'gomii-theme'

/** The theme of this device. */
export function readTheme(): Theme {
  try {
    const stored = localStorage.getItem(KEY)
    return THEMES.find((t) => t.id === stored)?.id ?? 'harbour'
  } catch {
    return 'harbour'
  }
}

export function applyTheme(id: Theme) {
  document.documentElement.dataset.theme = id
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', THEMES.find((t) => t.id === id)!.bg)
}

export function setTheme(id: Theme) {
  applyTheme(id)
  try {
    localStorage.setItem(KEY, id)
  } catch {
    // It lasts until the next start.
  }
}
