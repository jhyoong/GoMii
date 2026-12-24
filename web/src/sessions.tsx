import { useEffect, useState } from 'preact/hooks'
import { getProjects, getSessions, getState, logout, type Group, type Listed, type Projects, type State } from './api'
import { number, useLive } from './live'
import { exact } from './text'
import { Failed, Loading, Offline } from './parts'

interface Data {
  app: State
  appNumber: number
  projects: Projects
  groups: Group[]
}

const STEP = 20

export function Sessions({ loggedOut }: { loggedOut(): void }) {
  const [limit, setLimit] = useState(STEP)
  const [error, setError] = useState('')
  const live = useLive<Data>(
    'sessions-' + limit,
    async () => {
      const app = await getState()
      const [projects, groups] = await Promise.all([getProjects(), getSessions(limit)])
      return { data: { app, appNumber: number(app.lastEvent), projects, groups }, after: app.lastEvent }
    },
    (data, e, n) => {
      if (e.type === 'changed') return 'reload'
      if (e.type !== 'state' || n <= data.appNumber) return data
      const app = e as unknown as State
      // A session that starts can be a new one.
      if (app.session && app.session !== data.app.session) return 'reload'
      return { ...data, app, appNumber: n }
    },
  )
  const { data } = live
  // The TUI changes sessions too, and nobody tells GoMii.
  useEffect(() => {
    const back = () => document.visibilityState === 'visible' && live.reload()
    document.addEventListener('visibilitychange', back)
    return () => document.removeEventListener('visibilitychange', back)
  }, [live.reload])

  async function leave() {
    try {
      await logout()
      loggedOut()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  if (live.failed) return <Failed error={live.failed} loggedOut={loggedOut} />
  return (
    <main class="page">
      {!live.online && <Offline />}
      <header>
        <h1>Sessions</h1>
        <button class="quiet" onClick={leave}>
          Log out
        </button>
      </header>
      {(error || data?.app.error) && (
        <p class="error" role="alert">
          {error || data?.app.error}
        </p>
      )}
      {!data && <Loading />}
      {data?.projects.projects.length === 0 && (
        <p>
          No projects yet. Add folders to <code>projects</code> in <code>~/.gomii/config.json</code>, then restart GoMii.
        </p>
      )}
      {data?.projects.projects.map((p) => {
        const group = data.groups.find((g) => g.project === p.path)
        return (
          <section key={p.path}>
            <div class="project">
              <div>
                <h2>{p.name}</h2>
                <p class="soft-text">{p.path}</p>
              </div>
              {!p.error && (
                <a class="button" href={'#/new/' + encodeURIComponent(p.path)}>
                  New session
                </a>
              )}
            </div>
            {p.error && <p class="error">{p.error}</p>}
            <ul class="list">
              {group?.sessions.map((s) => (
                <Row key={s.id} s={s} app={data.app} />
              ))}
            </ul>
            {group && group.total === 0 && <p class="soft-text">No sessions yet.</p>}
            {group && group.sessions.length < group.total && (
              <button class="quiet" onClick={() => setLimit(limit * 5)}>
                Show more of {group.total}
              </button>
            )}
          </section>
        )
      })}
    </main>
  )
}

/** What a session does now. waits: only the user can go on. */
export function mark(s: Listed, app: State): { text: string; waits?: boolean } | undefined {
  if (app.session === s.id) {
    if (app.process === 'waiting') return { text: 'Waits for you', waits: true }
    if (app.process === 'running') return { text: 'Running' }
    return undefined
  }
  if (s.live) return { text: s.lockMode === 'background' ? 'Running in the background' : 'Open in a terminal' }
  if (s.parked) return { text: 'Waits for you', waits: true }
  return undefined
}

function Row({ s, app }: { s: Listed; app: State }) {
  const m = mark(s, app)
  return (
    <li>
      <a href={'#/s/' + encodeURIComponent(s.id)}>
        <span class="title">{exact(s.title.replace(/\s+/g, ' ').trim()) || 'Without a title'}</span>
        <span class="soft-text">{ago(new Date(s.lastActive))}</span>
        {m && <span class={m.waits ? 'mark waits' : 'mark'}>{m.text}</span>}
      </a>
    </li>
  )
}

const words = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

export function ago(then: Date, now = new Date()): string {
  const minutes = Math.round((then.getTime() - now.getTime()) / 60_000)
  if (minutes > -1) return 'just now'
  if (minutes > -60) return words.format(minutes, 'minute')
  if (minutes > -60 * 24) return words.format(Math.round(minutes / 60), 'hour')
  if (minutes > -60 * 24 * 7) return words.format(Math.round(minutes / 60 / 24), 'day')
  return then.toLocaleDateString('en', { day: 'numeric', month: 'short', year: 'numeric' })
}
