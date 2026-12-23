import { useEffect, useState } from 'preact/hooks'
import { ApiError, getProjects, getState, hasKey, type Project } from './api'
import { follow, type Stream } from './stream'
import { Login } from './login'
import { Sessions } from './sessions'

const RETRY_MS = 2000

type View = { name: 'loading' } | { name: 'login' } | { name: 'sessions'; projects: Project[] }

export function App() {
  const [view, setView] = useState<View>({ name: 'loading' })
  const [online, setOnline] = useState(true)
  const [visit, setVisit] = useState(0) // a new number loads everything again

  useEffect(() => {
    let gone = false
    let stream: Stream | undefined
    let retry: ReturnType<typeof setTimeout> | undefined

    let newest = 0 // number of the newest load; older ones are ignored

    async function load() {
      const me = ++newest
      clearTimeout(retry)
      if (!hasKey()) {
        setView({ name: 'login' }) // the cookie alone is not enough
        return
      }
      try {
        const [state, projects] = await Promise.all([getState(), getProjects()])
        if (gone || me !== newest) return
        setOnline(true)
        setView({ name: 'sessions', projects })
        stream = follow(state.lastEvent, {
          event: () => {}, // nothing sends events before gohome is connected
          online: setOnline,
          reload: again,
        })
      } catch (e) {
        if (gone || me !== newest) return
        if (e instanceof ApiError && e.status === 401) {
          setOnline(true)
          setView({ name: 'login' })
          return
        }
        setOnline(false)
        again()
      }
    }
    function again() {
      stream = undefined
      if (!gone) retry = setTimeout(load, RETRY_MS)
    }
    const visible = () => {
      if (document.visibilityState !== 'visible') return
      if (stream) stream.wake()
      else load()
    }

    load()
    document.addEventListener('visibilitychange', visible)
    return () => {
      gone = true
      clearTimeout(retry)
      stream?.close()
      document.removeEventListener('visibilitychange', visible)
    }
  }, [visit])

  const restart = () => setVisit((n) => n + 1)
  return (
    <>
      {!online && (
        <p class="offline" role="status">
          Not connected. Trying again.
        </p>
      )}
      {view.name === 'login' && <Login done={restart} />}
      {view.name === 'sessions' && <Sessions projects={view.projects} loggedOut={restart} />}
    </>
  )
}
