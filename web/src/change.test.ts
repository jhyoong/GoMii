import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { sendMessage } from './api'

const fetched = vi.fn()
beforeEach(() => {
  vi.useFakeTimers()
  fetched.mockReset()
  vi.stubGlobal('fetch', fetched)
  vi.stubGlobal('localStorage', { getItem: () => 'k', removeItem: () => {} })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

test('a lost request is sent again with the same ID', async () => {
  fetched.mockRejectedValueOnce(new TypeError('network')).mockResolvedValueOnce(Response.json({ result: 'sent' }))
  const answer = sendMessage('s', { text: 'hi' })
  await vi.runAllTimersAsync()
  expect(await answer).toEqual({ result: 'sent' })
  const ids = fetched.mock.calls.map((c) => c[1].headers['X-GoMii-Request'])
  expect(ids.length).toBe(2)
  expect(ids[0]).toMatch(/^[0-9a-f]{32}$/)
  expect(ids[1]).toBe(ids[0])
})

test('a refusal is final and has its code', async () => {
  fetched.mockResolvedValueOnce(new Response('Busy.\n', { status: 409, headers: { 'X-GoMii-Code': 'busy' } }))
  await expect(sendMessage('s', { text: 'hi' })).rejects.toMatchObject({ status: 409, code: 'busy', message: 'Busy.' })
  expect(fetched).toHaveBeenCalledTimes(1)
})
