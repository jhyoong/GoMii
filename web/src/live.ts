import { useCallback, useEffect, useRef, useState } from 'preact/hooks'
import { ApiError, hasKey } from './api'
import { follow, type Stream } from './stream'
import type { Event } from './transcript'

const RETRY_MS = 2000

/** The number in an event ID. */
export const number = (id: string) => Number(id.split('-')[1])

export interface Live<T> {
  data?: T
  online: boolean
  /** Why the data cannot be loaded. Trying again does not help. */
  failed?: ApiError
  reload(): void
}

/**
 * Loads data and keeps it up to date with the event stream, also after the
 * phone slept. A new key loads other data. apply returns the data after an
 * event, or 'reload'.
 */
export function useLive<T>(
  key: string,
  load: () => Promise<{ data: T; after: string }>,
  apply: (data: T, event: Event & Record<string, unknown>, number: number) => T | 'reload',
): Live<T> {
  const [shown, setShown] = useState<{ key: string; data?: T; failed?: ApiError }>({ key })
  const [online, setOnline] = useState(true)
  const now = useRef({ load, apply })
  now.current = { load, apply }
  const again = useRef(() => {})

  useEffect(() => {
    let gone = false
    let stream: Stream | undefined
    let timer: ReturnType<typeof setTimeout> | undefined
    let newest = 0 // number of the newest load; older ones are ignored
    let data: T

    async function start() {
      const me = ++newest
      clearTimeout(timer)
      try {
        // The cookie alone is not enough.
        if (!hasKey()) throw new ApiError(401, 'Log in first.')
        const loaded = await now.current.load()
        if (gone || me !== newest) return
        stream?.close()
        data = loaded.data
        setOnline(true)
        setShown({ key, data })
        stream = follow(loaded.after, {
          event(e, id) {
            const next = now.current.apply(data, e as Event & Record<string, unknown>, number(id))
            if (next === 'reload') return void start()
            if (next === data) return
            data = next
            setShown({ key, data })
          },
          online: setOnline,
          reload: later,
        })
      } catch (e) {
        if (gone || me !== newest) return
        if (e instanceof ApiError && e.status !== 0 && e.status < 500) {
          stream?.close()
          setOnline(true)
          setShown({ key, failed: e })
          return
        }
        setOnline(false)
        later()
      }
    }
    function later() {
      stream?.close() // a load can fail while the stream is still open
      stream = undefined
      if (!gone) timer = setTimeout(start, RETRY_MS)
    }
    const visible = () => {
      if (document.visibilityState !== 'visible') return
      if (stream) stream.wake()
      else start()
    }

    again.current = start
    start()
    document.addEventListener('visibilitychange', visible)
    window.addEventListener('online', visible)
    return () => {
      gone = true
      clearTimeout(timer)
      stream?.close()
      document.removeEventListener('visibilitychange', visible)
      window.removeEventListener('online', visible)
    }
  }, [key])

  const reload = useCallback(() => again.current(), [])
  return shown.key === key ? { ...shown, online, reload } : { online, reload }
}
