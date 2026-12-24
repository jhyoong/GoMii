import { useEffect, useState } from 'preact/hooks'
import { getProjects, getSessions, getState, type Group, type Listed, type Project, type Projects, type State } from './api'
import { Icon, IconButton, type IconName } from './icons'
import { number, useLive } from './live'
import { exact } from './text'
import { Failed, Loading, Offline } from './parts'
import { AppSettings } from './settings'

interface Data {
  app: State
  appNumber: number
  projects: Projects
  groups: Group[]
}

const STEP = 20
const REFRESH_MS = 60_000

/** wide: the list stays next to the session that is open. */
export function Sessions({ wide, open, loggedOut }: { wide: boolean; open?: string; loggedOut(): void }) {
  const [limit, setLimit] = useState(STEP)
  const [settings, setSettings] = useState(false)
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
  // A list that stays open would show old times.
  useEffect(() => {
    if (!wide) return
    const timer = setInterval(() => document.visibilityState === 'visible' && live.reload(), REFRESH_MS)
    return () => clearInterval(timer)
  }, [wide, live.reload])

  if (live.failed) return <Failed error={live.failed} loggedOut={loggedOut} />
  const { waits, rest } = data ? arrange(data.projects.projects, data.groups, data.app) : { waits: [], rest: [] }
  const Root = wide ? 'nav' : 'main' // a page has one main
  return (
    <Root class="sessions" aria-label="Sessions">
      <header class="bar">
        <h1>Sessions</h1>
        <IconButton icon="gear" label="Settings" onClick={() => setSettings(true)} />
      </header>
      {!live.online && <Offline />}
      {data?.app.error && (
        <p class="error" role="alert">
          {data.app.error}
        </p>
      )}
      {!data && <Loading />}
      {waits.length > 0 && (
        <ul class="waits">
          {waits.map(({ s, project }) => (
            <li key={s.id}>
              <a class="session" href={'#/s/' + encodeURIComponent(s.id)} aria-current={s.id === open ? 'page' : undefined}>
                <Icon name="clock" />
                <span>
                  <span class="title">{title(s)}</span>
                  <small>Waits for you in {project}</small>
                </span>
              </a>
            </li>
          ))}
        </ul>
      )}
      {data?.projects.projects.length === 0 && (
        <p>
          No projects yet. Add folders to <code>projects</code> in <code>~/.gomii/config.json</code>, then restart GoMii.
        </p>
      )}
      {rest.map(({ project: p, showPath, total, loaded, sessions }) => (
        <section key={p.path}>
          <header class="project">
            <h2 title={p.path}>
              {p.name}
              {showPath && <small>{p.path}</small>}
            </h2>
            {!p.error && (
              <a class="only-icon" href={'#/new/' + encodeURIComponent(p.path)} aria-label={'New session in ' + p.name} title="New session">
                <Icon name="plus" />
              </a>
            )}
          </header>
          {p.error && <p class="error">{p.error}</p>}
          <ul>
            {sessions.map((s) => (
              <Row key={s.id} s={s} app={data!.app} open={s.id === open} />
            ))}
          </ul>
          {total === 0 && <p class="soft-text">No sessions yet.</p>}
          {total !== undefined && loaded < total && (
            <button class="quiet" onClick={() => setLimit(limit * 5)}>
              Show more of {total}
            </button>
          )}
        </section>
      ))}
      {settings && <AppSettings close={() => setSettings(false)} loggedOut={loggedOut} />}
    </Root>
  )
}

/** Sessions that wait for the user come first, whatever their project. */
export function arrange(projects: Project[], groups: Group[], app: State) {
  const waits: { s: Listed; project: string }[] = []
  const rest = projects.map((project) => {
    const group = groups.find((g) => g.project === project.path)
    const sessions = (group?.sessions ?? []).filter((s) => {
      if (!mark(s, app)?.waits) return true
      waits.push({ s, project: project.name })
      return false
    })
    const showPath = projects.some((p) => p !== project && p.name === project.name)
    return { project, showPath, total: group?.total, loaded: group?.sessions.length ?? 0, sessions }
  })
  return { waits, rest }
}

/** What a session does now. waits: only the user can go on. */
export function mark(s: Listed, app: State): { icon: IconName; text: string; waits?: boolean } | undefined {
  if (app.session === s.id) {
    if (app.process === 'waiting') return { icon: 'clock', text: 'Waits for you', waits: true }
    if (app.process === 'running') return { icon: 'spinner', text: 'Running' }
    return undefined
  }
  if (s.live) {
    return s.lockMode === 'background'
      ? { icon: 'spinner', text: 'Running in the background' }
      : { icon: 'terminal', text: 'Open in a terminal' }
  }
  if (s.parked) return { icon: 'clock', text: 'Waits for you', waits: true }
  return undefined
}

const title = (s: Listed) => exact(s.title.replace(/\s+/g, ' ').trim()) || 'Without a title'

function Row({ s, app, open }: { s: Listed; app: State; open: boolean }) {
  const m = mark(s, app)
  const last = new Date(s.lastActive)
  return (
    <li>
      <a class="session" href={'#/s/' + encodeURIComponent(s.id)} aria-current={open ? 'page' : undefined}>
        {m ? <Icon name={m.icon} label={m.text} /> : <Icon name="dot" />}
        <span class="title">{title(s)}</span>
        <time dateTime={s.lastActive} title={last.toLocaleString()}>
          {short(last)}
        </time>
      </a>
    </li>
  )
}

/** The time since then, or the date after a week. */
export function short(then: Date, now = new Date()): string {
  const minutes = Math.floor((now.getTime() - then.getTime()) / 60_000)
  if (minutes < 1) return 'now'
  if (minutes < 60) return minutes + ' min'
  if (minutes < 60 * 24) return Math.floor(minutes / 60) + ' h'
  if (minutes < 60 * 24 * 7) return Math.floor(minutes / 60 / 24) + ' d'
  const year = then.getFullYear() === now.getFullYear() ? undefined : 'numeric'
  return then.toLocaleDateString('en', { day: 'numeric', month: 'short', year })
}
