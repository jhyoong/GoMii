import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { follow, SILENCE_MS } from './stream'

class FakeSource extends EventTarget {
  static all: FakeSource[] = []
  readyState = 1
  constructor(public url: string) {
    super()
    FakeSource.all.push(this)
  }
  close() {
    this.readyState = 2
  }
  emit(type: string, data = '{}', lastEventId = '') {
    this.dispatchEvent(new MessageEvent(type, { data, lastEventId }))
  }
}

const now = () => FakeSource.all.at(-1)!

function setup() {
  const h = { event: vi.fn(), online: vi.fn(), reload: vi.fn() }
  return { h, stream: follow('e-5', h) }
}

beforeEach(() => {
  vi.useFakeTimers()
  FakeSource.all = []
  vi.stubGlobal('EventSource', Object.assign(FakeSource, { CLOSED: 2 }))
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

test('starts at the given event and passes events on', () => {
  const { h } = setup()
  expect(now().url).toBe('/api/events?after=e-5')
  now().emit('open')
  expect(h.online).toHaveBeenLastCalledWith(true)
  now().emit('message', '{"n":1}', 'e-6')
  expect(h.event).toHaveBeenCalledWith({ n: 1 }, 'e-6')
})

test('wake reconnects from the last event and closes the old connection', () => {
  const { h, stream } = setup()
  const old = now()
  old.emit('message', '{"n":1}', 'e-6')
  stream.wake()
  expect(old.readyState).toBe(2)
  expect(now().url).toBe('/api/events?after=e-6')
  old.emit('message', '{"n":2}', 'e-7') // was already on its way: comes again
  expect(h.event).toHaveBeenCalledTimes(1)
})

test('reconnects when nothing comes for too long', () => {
  setup()
  vi.advanceTimersByTime(SILENCE_MS - 1)
  now().emit('beat')
  vi.advanceTimersByTime(SILENCE_MS - 1)
  expect(FakeSource.all.length).toBe(1)
  vi.advanceTimersByTime(1)
  expect(FakeSource.all.length).toBe(2)
})

test('reset asks for a reload once and ends the stream', () => {
  const { h } = setup()
  now().emit('reset')
  expect(h.reload).toHaveBeenCalledTimes(1)
  expect(now().readyState).toBe(2)
  vi.advanceTimersByTime(SILENCE_MS * 2)
  expect(FakeSource.all.length).toBe(1)
})

test('a lost connection is offline, a refused one is a reload', () => {
  const { h } = setup()
  now().readyState = 0 // the browser tries again by itself
  now().emit('error')
  expect(h.online).toHaveBeenLastCalledWith(false)
  expect(h.reload).not.toHaveBeenCalled()
  now().readyState = 2 // the browser gave up, for example after a 401
  now().emit('error')
  expect(h.reload).toHaveBeenCalledTimes(1)
})

test('close stops everything', () => {
  const { stream } = setup()
  stream.close()
  stream.wake()
  vi.advanceTimersByTime(SILENCE_MS * 2)
  expect(FakeSource.all.length).toBe(1)
  expect(now().readyState).toBe(2)
})
