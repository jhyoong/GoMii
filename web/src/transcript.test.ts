import { expect, test } from 'vitest'
import runs from './testdata/runs.json'
import type { Snapshot } from './api'
import { apply, fromSnapshot, tokens, type Chats, type Event } from './transcript'

const play = (chats: Chats, root: string, events: Event[]) => events.reduce((c, e) => apply(c, root, e), chats)

/** What both ways must agree on. Notes and "started" come with events only. */
const plain = (chats: Chats) =>
  Object.fromEntries(
    Object.entries(chats).map(([id, c]) => [
      id,
      c.items
        .filter((i) => i.kind !== 'note')
        .map((i) => (i.kind === 'tool' ? { ...i, started: undefined, images: undefined } : i)),
    ]),
  )

// The runs were recorded from the real gohome with `make record`.
for (const run of runs) {
  const before = run.before as unknown as Snapshot
  const after = run.after as unknown as Snapshot
  const events = run.events as unknown as Event[]

  test('snapshot and events give the next snapshot: ' + run.name, () => {
    const chats = play(fromSnapshot(before), before.id, events)
    expect(plain(chats)).toEqual(plain(fromSnapshot(after)))
    expect(chats[before.id].doing).toBe('')
  })

  test('a reload between any two events changes nothing: ' + run.name, () => {
    const whole = play(fromSnapshot(before), before.id, events)
    for (let n = 0; n <= events.length; n++) {
      const cut = play(play(fromSnapshot(before), before.id, events.slice(0, n)), before.id, events.slice(n))
      expect(cut).toEqual(whole)
    }
  })
}

const chat = (events: Event[]) => play({ s: { items: [], doing: '', usage: {} } }, 's', events).s

test('events of other sessions do nothing', () => {
  const chats: Chats = { s: { items: [], doing: '', usage: {} } }
  expect(apply(chats, 's', { kind: 'token_delta', sessionID: 'x', textDelta: 'hi' })).toBe(chats)
})

test('an error is shown once', () => {
  const c = chat([
    { type: 'user_message', session: 's', text: 'go' },
    { kind: 'error', sessionID: 's', errMessage: 'boom' },
    { type: 'run_end', session_id: 's', outcome: 'error', error: 'boom' },
  ])
  expect(c.items.filter((i) => i.kind === 'note')).toEqual([{ kind: 'note', text: 'boom', bad: true }])
})

test('a stop after some work says so', () => {
  const c = chat([
    { type: 'user_message', session: 's', text: 'go' },
    { kind: 'tool_call_done', sessionID: 's', toolCallID: 'a', toolName: 'shell', inputJSON: '{}' },
    { type: 'run_end', session_id: 's', outcome: 'cancelled' },
  ])
  expect(c.items.at(-1)).toMatchObject({ kind: 'note', text: 'Stopped.' })
})

test('compaction lowers the token count until the next request', () => {
  const c = chat([
    { kind: 'usage_updated', sessionID: 's', usage: { inputTokens: 9000, outputTokens: 1000 } },
    { kind: 'compacted', sessionID: 's', compactBefore: 8000, compactAfter: 500 },
  ])
  expect(tokens(c.usage)).toBe(2500)
})
