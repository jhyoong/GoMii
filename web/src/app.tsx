import { useCallback, useEffect, useState } from 'preact/hooks'
import { ChatScreen } from './chat'
import { Login } from './login'
import { NewSession } from './new'
import { Sessions } from './sessions'

export type Route = { name: 'sessions' } | { name: 'new'; project: string } | { name: 'chat'; id: string; child?: string }

export function route(hash: string): Route {
  const [, name, a, b] = hash.split('/')
  try {
    if (name === 'new' && a) return { name, project: decodeURIComponent(a) }
    if (name === 's' && a) return { name: 'chat', id: decodeURIComponent(a), child: b ? decodeURIComponent(b) : undefined }
  } catch {
    // Not a valid address.
  }
  return { name: 'sessions' }
}

/** The list and a session next to each other. style.css has the same width. */
const WIDE = '(min-width: 1000px)'

function useWide(): boolean {
  const [wide, setWide] = useState(() => matchMedia(WIDE).matches)
  useEffect(() => {
    const query = matchMedia(WIDE)
    const change = () => setWide(query.matches)
    query.addEventListener('change', change)
    return () => query.removeEventListener('change', change)
  }, [])
  return wide
}

export function App() {
  const wide = useWide()
  const [at, setAt] = useState(() => route(location.hash))
  const [visit, setVisit] = useState(0) // a new number loads everything again
  const [login, setLogin] = useState(false)
  useEffect(() => {
    const go = () => setAt(route(location.hash))
    window.addEventListener('hashchange', go)
    return () => window.removeEventListener('hashchange', go)
  }, [])

  // iOS puts the keyboard over the page and does not make the page smaller.
  useEffect(() => {
    const v = window.visualViewport
    if (!v) return
    const fit = () => {
      document.documentElement.style.setProperty('--height', v.height + 'px')
      window.scrollTo(0, 0)
    }
    fit()
    v.addEventListener('resize', fit)
    return () => v.removeEventListener('resize', fit)
  }, [])

  const loggedOut = useCallback(() => setLogin(true), [])
  if (login) {
    const done = () => {
      setVisit((n) => n + 1)
      setLogin(false)
    }
    return <Login done={done} />
  }
  // The order and the keys are the same for both widths, so a chat stays as it
  // is when the window changes.
  return (
    <div class="panes">
      {(wide || at.name === 'sessions') && (
        <Sessions key={'list' + visit} wide={wide} open={at.name === 'chat' ? at.id : undefined} loggedOut={loggedOut} />
      )}
      {at.name === 'new' && <NewSession key={'new' + visit + at.project} path={at.project} loggedOut={loggedOut} />}
      {at.name === 'chat' && <ChatScreen key={'chat' + visit + at.id} id={at.id} child={at.child} loggedOut={loggedOut} />}
      {wide && at.name === 'sessions' && (
        <main class="nothing" key="nothing">
          <p>Pick a session, or start a new one.</p>
        </main>
      )}
    </div>
  )
}
