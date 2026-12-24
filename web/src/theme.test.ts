import { afterEach, expect, test, vi } from 'vitest'
import css from './theme.css?raw'
import { readTheme, THEMES } from './theme'

afterEach(() => vi.unstubAllGlobals())
const stored = (value: string | null) => vi.stubGlobal('localStorage', { getItem: () => value })

test('the stored theme', () => {
  stored('pine')
  expect(readTheme()).toBe('pine')
  for (const bad of [null, '', 'light', 'constructor']) {
    stored(bad)
    expect(readTheme()).toBe('harbour')
  }
})

test('storage that cannot be read', () => {
  vi.stubGlobal('localStorage', {
    getItem: () => {
      throw new Error('denied')
    },
  })
  expect(readTheme()).toBe('harbour')
})

test('theme.css and theme.ts have the same themes and backgrounds', () => {
  expect(THEMES.map((t) => t.id)).toEqual(['harbour', 'graphite', 'pine'])
  for (const t of THEMES) expect(css).toMatch(new RegExp(`\\[data-theme='${t.id}'\\][^}]*--bg: ${t.bg};`))
})
