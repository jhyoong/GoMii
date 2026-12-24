import { beforeEach, expect, test, vi } from 'vitest'
import { hasKey, login, logout } from './api'

const fetched = vi.fn()

beforeEach(() => {
  const items = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (k: string) => items.get(k) ?? null,
    setItem: (k: string, v: string) => items.set(k, v),
    removeItem: (k: string) => items.delete(k),
  })
  fetched.mockReset()
  vi.stubGlobal('fetch', fetched)
})

test('the key of the login is kept and sent until logout', async () => {
  expect(hasKey()).toBe(false)
  fetched.mockResolvedValueOnce(Response.json({ key: 'k1' }))
  await login('pw')
  expect(hasKey()).toBe(true)

  fetched.mockResolvedValueOnce(new Response(null, { status: 204 }))
  await logout()
  expect(fetched.mock.lastCall![1].headers['X-GoMii-Key']).toBe('k1')
  expect(hasKey()).toBe(false)
})

test('a refused key is forgotten, so the app asks for the password', async () => {
  fetched.mockResolvedValueOnce(Response.json({ key: 'old' }))
  await login('pw')
  fetched.mockResolvedValueOnce(new Response('Log in first.', { status: 401 }))
  await expect(logout()).rejects.toThrow('Log in first.')
  expect(hasKey()).toBe(false)
})
