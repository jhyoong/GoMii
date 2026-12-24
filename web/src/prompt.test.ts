import { expect, test } from 'vitest'
import { GUARD_MS, heading } from './prompt'

test('titles of approvals', () => {
  expect(heading('shell', false)).toBe('Allow this shell command?')
  expect(heading('shell', true)).toBe('Allow this shell command of a subagent?')
  expect(heading('web_fetch', false)).toBe('Allow web_fetch?')
  expect(heading('web_fetch', true)).toBe('Allow web_fetch for a subagent?')
  expect(heading('sh\u200bell', false)).toBe('Allow sh\\u200bell?')
})

test('the guard time', () => expect(GUARD_MS).toBe(500))
