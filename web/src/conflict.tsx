import { useState } from 'preact/hooks'
import { act, ApiError, getState } from './api'

interface Conflict {
  asks: boolean // the other session waits for an answer
  other: string
}

/**
 * GoMii runs one session at a time. run does something that can be refused for
 * that, and panel then lets the user choose what happens to the other session.
 */
export function useConflict() {
  const [conflict, setConflict] = useState<Conflict>()
  const [busy, setBusy] = useState(false)

  async function run(work: () => Promise<void>) {
    setConflict(undefined)
    try {
      await work()
    } catch (e) {
      if (e instanceof ApiError && (e.code === 'busy' || e.code === 'busy_asks')) {
        const { session } = await getState()
        if (session) {
          setConflict({ asks: e.code === 'busy_asks', other: session })
          throw new Error('') // the panel says it
        }
      }
      throw e
    }
  }

  async function end(what: 'stop' | 'park') {
    setBusy(true)
    try {
      await act(conflict!.other, what)
      setConflict(undefined)
    } finally {
      setBusy(false)
    }
  }

  const panel = conflict && (
    <div class="conflict" role="alert">
      <p>
        {conflict.asks
          ? 'Another session waits for your answer. Only one session can run at a time.'
          : 'Another session is running. Only one session can run at a time.'}
      </p>
      <div class="row">
        <a class="button soft" href={'#/s/' + encodeURIComponent(conflict.other)}>
          Open it
        </a>
        <button type="button" class="soft" disabled={busy} onClick={() => end('stop')}>
          Stop it
        </button>
        {conflict.asks && (
          <button type="button" class="soft" disabled={busy} onClick={() => end('park')}>
            Put it aside
          </button>
        )}
      </div>
      <p class="soft-text">
        {conflict.asks ? 'A session you put aside keeps its question. ' : ''}Your message stays in the box. Send it when the other session has made room.
      </p>
    </div>
  )
  return { run, panel }
}
