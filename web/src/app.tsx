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

export function App() {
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
  switch (at.name) {
    case 'sessions':
      return <Sessions key={visit} loggedOut={loggedOut} />
    case 'new':
      return <NewSession key={visit} path={at.project} loggedOut={loggedOut} />
    case 'chat':
      return <ChatScreen key={visit + at.id} id={at.id} child={at.child} loggedOut={loggedOut} />
  }
}
