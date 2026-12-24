export interface Handlers {
  event(data: unknown, id: string): void
  online(yes: boolean): void
  /** The missed events are gone, or the server refused: load the state again. */
  reload(): void
}

export interface Stream {
  /** Reconnect now. iOS cuts connections in the background without telling. */
  wake(): void
  close(): void
}

/** The server sends a beat every 15 seconds. */
export const SILENCE_MS = 40_000

/** Follows the event stream from the event `after`, over any number of reconnects. */
export function follow(after: string, h: Handlers): Stream {
  let last = after
  let source: EventSource | undefined
  let timer: ReturnType<typeof setTimeout>
  let closed = false

  const alive = () => {
    clearTimeout(timer)
    timer = setTimeout(open, SILENCE_MS)
  }

  function open() {
    source?.close()
    const s = new EventSource('/api/events?after=' + encodeURIComponent(last))
    source = s
    alive()
    // An event of an old connection comes again on the new one.
    const on = (type: string, f: (e: MessageEvent<string>) => void) =>
      s.addEventListener(type, (e) => {
        if (!closed && s === source) f(e as MessageEvent<string>)
      })
    on('open', () => {
      alive()
      h.online(true)
    })
    on('beat', alive)
    on('message', (e) => {
      alive()
      last = e.lastEventId
      h.event(JSON.parse(e.data), e.lastEventId)
    })
    on('reset', () => {
      close()
      h.reload()
    })
    on('error', () => {
      h.online(false)
      if (s.readyState !== EventSource.CLOSED) return
      close()
      h.reload()
    })
  }

  function close() {
    closed = true
    clearTimeout(timer)
    source?.close()
  }

  open()
  return {
    wake: () => {
      if (!closed) open()
    },
    close,
  }
}
