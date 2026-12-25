import { expect, test } from 'vitest'
import { route } from './app'
import { wordAt } from './composer'
import { mark } from './sessions'
import { exact, Markdown, safeURL } from './text'
import type { Listed, State } from './api'

test('hidden characters become visible', () => {
  expect(exact('rm\u202e -rf\u0007 \u200bx\u001b[0m')).toBe('rm\\u202e -rf\\u0007 \\u200bx\\u001b[0m')
  expect(exact('\u{e0041}')).toBe('\\ue0041')
  expect(exact('tab\tand\nnewline, é 漢字 😀')).toBe('tab\tand\nnewline, é 漢字 😀')
})

test('only links to pages are links', () => {
  expect(safeURL('https://a.example/x')).toBe('https://a.example/x')
  for (const bad of ['javascript:alert(1)', 'data:text/html,x', '/api/logout', ' JaVaScRiPt:x', 'x']) {
    expect(safeURL(bad)).toBeUndefined()
  }
})

/** All element names and text in a tree of elements. */
function walk(node: any, tags: string[] = [], text: string[] = []) {
  if (Array.isArray(node)) node.forEach((n) => walk(n, tags, text))
  else if (typeof node === 'string') text.push(node)
  else if (node?.type) {
    if (typeof node.type === 'function') walk(node.type(node.props), tags, text)
    else {
      tags.push(node.type)
      walk(node.props.children, tags, text)
    }
  }
  return { tags, text: text.join('') }
}
const markdown = (text: string) => walk((Markdown as any).type({ text }))

test('HTML and images of the model are text', () => {
  const { tags, text } = markdown('<img src=x onerror=alert(1)>\n\n<b>hi</b> ![pic](https://evil.example/?q=secret)')
  expect(tags).not.toContain('img')
  expect(tags).not.toContain('b')
  expect(text).toContain('<img src=x onerror=alert(1)>')
  expect(text).toContain('Image: pic')
})

test('Markdown', () => {
  const { tags, text } = markdown('# Head\n\n**bold** and `a<b && c`, 1 < 2 &amp; 3\n\n- one\n- [x] two\n\n```js\nif (a < b) {}\n```\n\n|a|b|\n|-|-|\n|1|2|')
  for (const t of ['strong', 'code', 'ul', 'li', 'pre', 'table', 'td']) expect(tags).toContain(t)
  expect(text).toContain('a<b && c')
  expect(text).toContain('1 < 2')
  expect(text).toContain('if (a < b) {}')
  expect(markdown('`&lt;` &lt;').text).toBe('&lt; <')
})

test('the word at the cursor', () => {
  expect(wordAt('see @ma', 7, '@')).toEqual({ from: 4, word: 'ma' })
  expect(wordAt('see @ma ', 8, '@')).toBeUndefined()
  expect(wordAt('me@home', 7, '@')).toBeUndefined()
  expect(wordAt('/com', 4, '/')).toEqual({ from: 0, word: 'com' })
})

test('addresses', () => {
  expect(route('')).toEqual({ name: 'sessions' })
  expect(route('#/s/abc')).toEqual({ name: 'chat', id: 'abc', child: undefined })
  expect(route('#/s/abc/def')).toEqual({ name: 'chat', id: 'abc', child: 'def' })
  expect(route('#/new/' + encodeURIComponent('/home/me/a b'))).toEqual({ name: 'new', project: '/home/me/a b' })
  expect(route('#/s/%')).toEqual({ name: 'sessions' })
})

test('marks', () => {
  const s = { id: 'a', parked: false, live: false } as Listed
  const app = { process: 'none' } as State
  expect(mark(s, app)).toBeUndefined()
  expect(mark({ ...s, parked: true }, app)).toEqual({ icon: 'clock', text: 'Waits for you', waits: true })
  expect(mark({ ...s, live: true, lockMode: 'foreground' }, app)).toEqual({ icon: 'terminal', text: 'Open in a terminal' })
  expect(mark({ ...s, live: true, lockMode: 'background' }, app)).toEqual({ icon: 'spinner', text: 'Running in the background' })
  expect(mark({ ...s, live: true }, { ...app, session: 'a', process: 'running' })).toEqual({ icon: 'spinner', text: 'Running' })
  expect(mark({ ...s, live: true }, { ...app, session: 'a', process: 'waiting' })?.waits).toBe(true)
})
