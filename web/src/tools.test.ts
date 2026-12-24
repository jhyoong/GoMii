import { expect, test } from 'vitest'
import { toolLine, toolState } from './tools'
import type { Tool } from './transcript'

const tool = (name: string, input: unknown) => ({ kind: 'tool', id: '1', name, input: JSON.stringify(input), images: [] }) as Tool

test('lines of tool calls', () => {
  expect(toolLine(tool('shell', { command: 'npm test' }))).toEqual({ icon: 'terminal', line: 'npm test' })
  const icons = { read: 'file', write: 'file', edit: 'pencil', web_fetch: 'globe', web_search: 'search', subagent: 'person', question: 'question', skill: 'book' }
  for (const [name, icon] of Object.entries(icons)) expect(toolLine(tool(name, {})).icon).toBe(icon)
  expect(toolLine(tool('question', { questions: [{ question: 'Which?' }] })).line).toBe('Which?')
  expect(toolLine(tool('shell', { command: 'x'.repeat(500) })).line).toHaveLength(200)
})

test('tools that GoMii does not know', () => {
  for (const name of ['deploy', 'constructor', '__proto__']) {
    expect(toolLine(tool(name, { path: 'x' }))).toEqual({ icon: 'wrench', name, line: 'x' })
  }
  expect(toolLine(tool('sh\u202eell', {})).name).toBe('sh\\u202eell')
})

test('hidden characters in a line become visible', () => {
  expect(toolLine(tool('shell', { command: 'rm\u202e x' })).line).toBe('rm\\u202e x')
})

test('input that is not JSON', () => {
  expect(toolLine({ ...tool('shell', ''), input: '{"comm' }).line).toBe('{"comm')
  expect(toolLine({ ...tool('shell', ''), input: 'null' }).line).toBe('null')
})

test('states of tool calls', () => {
  const t = tool('shell', {})
  expect(toolState({ ...t, result: 'no', failed: true }, true)).toBe('failed')
  expect(toolState({ ...t, result: '' }, false)).toBe('done')
  expect(toolState({ ...t, started: true }, false)).toBe('did not run')
  expect(toolState({ ...t, started: true }, true)).toBe('running')
  expect(toolState(t, true)).toBe('next')
})
