import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import {
  act,
  deleteSession,
  getProjects,
  getSession,
  sendMessage,
  setSession,
  takeReturned,
  type Mode,
  type Projects,
  type Snapshot,
  type State,
} from './api'
import { Composer, sendWords } from './composer'
import { useConflict } from './conflict'
import { Icon, IconButton, Ring } from './icons'
import { ItemView, Pending } from './items'
import { number, useLive } from './live'
import { Back, Failed, Loading, ModelPicker, modeName, ModePicker, Offline } from './parts'
import { PromptSheet } from './prompt'
import { Sheet } from './sheet'
import { exact } from './text'
import { apply, fromSnapshot, tokens, type Chats, type Item } from './transcript'

interface Data {
  s: Snapshot
  app: State
  appNumber: number
  chats: Chats
}

const SHOWN = 150 // items; older ones come with a button
const WATCH_MS = 2000

export function ChatScreen({ id, child, loggedOut }: { id: string; child?: string; loggedOut(): void }) {
  const [settings, setSettings] = useState<Projects>()
  const live = useLive<Data>(
    id,
    async () => {
      const s = await getSession(id)
      return { data: { s, app: s.app, appNumber: number(s.appEvent), chats: fromSnapshot(s) }, after: s.lastEvent }
    },
    (data, e, n) => {
      if (e.type === 'changed') return e.session === id ? 'reload' : data
      if (e.type === 'state') return n <= data.appNumber ? data : { ...data, app: e as unknown as State, appNumber: n }
      const chats = apply(data.chats, id, e)
      return chats === data.chats ? data : { ...data, chats }
    },
  )
  useEffect(() => {
    getProjects().then(setSettings, () => {}) // the chat works without it
  }, [])

  const { data } = live
  const mine = data?.app.session === id
  // A run without GoMii, or in a terminal, sends no events.
  const elsewhere = !!data && !mine && (data.s.state === 'running' || data.s.state === 'open')
  useEffect(() => {
    if (!elsewhere) return
    const timer = setInterval(() => document.visibilityState === 'visible' && live.reload(), WATCH_MS)
    return () => clearInterval(timer)
  }, [elsewhere, live.reload])

  if (live.failed) return <Failed error={live.failed} loggedOut={loggedOut} />
  if (!data) return <main class="page">{live.online ? <Loading /> : <Offline />}</main>
  return <Chat {...{ id, child, data, mine, elsewhere, settings }} online={live.online} />
}

interface ChatProps {
  id: string
  child?: string
  data: Data
  mine: boolean
  elsewhere: boolean
  settings?: Projects
  online: boolean
}

function Chat({ id, child, data, mine, elsewhere, settings, online }: ChatProps) {
  const { s, app, chats } = data
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  const [returned, setReturned] = useState<string>()
  const conflict = useConflict()

  const chat = chats[child ?? id]
  const process = mine ? app.process : 'none'
  const running = process === 'running' || process === 'waiting'
  const project = settings?.projects.find((p) => p.path === s.project)
  const model = (mine && app.model) || s.model
  const mode: Mode = (mine && app.mode) || s.nextMode || 'ask'
  const room = (mine && app.contextWindow) || project?.models.find((m) => m.name === model)?.contextWindow
  const full = room ? Math.round((tokens(chats[id].usage) / room) * 100) : undefined
  const queue = app.queue[id] ?? []
  const childRuns =
    running &&
    !!child &&
    Object.values(chats).some((c) => c.items.some((i) => i.kind === 'tool' && i.child === child && i.result === undefined))

  // The text of a cancelled message. The first browser that asks gets it.
  const waiting = !!app.returned[id]
  useEffect(() => {
    if (!waiting || child || elsewhere || document.visibilityState !== 'visible') return
    takeReturned(id).then(
      (text) => text && setReturned(text),
      () => {},
    )
  }, [waiting, child, elsewhere])

  async function attempt(work: () => Promise<unknown>) {
    setError('')
    try {
      await work()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  const first = chats[id].items.find((i) => i.kind === 'user')
  const title = child ? 'Subagent' : exact((first?.kind === 'user' && first.text.slice(0, 80)) || 'Session')

  return (
    <main class="chat">
      <header class="bar">
        {child ? <Back href={'#/s/' + encodeURIComponent(id)} label="Main chat" /> : <Back href="#/" label="Sessions" />}
        <h1>{title}</h1>
        {!child && <IconButton icon="tune" label="Session settings" onClick={() => setOpen(true)} />}
      </header>
      {!online && <Offline />}
      {app.prompt && !mine && (
        <a class="waiting other" href={'#/s/' + encodeURIComponent(app.session!)}>
          <Icon name="clock" />
          Another session waits for you. Open it.
        </a>
      )}

      <Timeline id={id} items={chat?.items ?? []} live={running}>
        {!chat && <p class="soft-text">This subagent is not in the session any more.</p>}
        {running && <p class="doing">{process === 'waiting' ? 'Waiting for you' : chat?.doing || 'Working'}</p>}
        {process === 'starting' && <p class="doing">Starting gohome</p>}
        <Pending steer={app.steers[child ?? id]} queue={child ? [] : queue} running={running} session={id} />
      </Timeline>

      <div class="below">
        {(error || app.error) && (
          <p class="error" role="alert">
            {error || app.error}
          </p>
        )}
        {conflict.panel}
        {mine && app.prompt ? (
          <PromptSheet key={app.prompt.id} prompt={app.prompt} subagent={app.prompt.session !== id} https={settings?.https ?? true} />
        ) : elsewhere ? (
          <div class="notice">
            <p>
              {s.state === 'running'
                ? 'This run goes on in the background. You can write again when it ends.'
                : 'This session is open in a terminal. Close it there to write here.'}
            </p>
            {s.state === 'running' && (
              <button class="soft" onClick={() => attempt(() => act(id, 'stop'))}>
                Stop the run
              </button>
            )}
          </div>
        ) : child && !childRuns ? null : (
          <>
            {!mine && s.state === 'parked' && (
              <div class="waiting">
                <Icon name="clock" />
                <p>A call waits for your answer.</p>
                <button onClick={() => attempt(() => conflict.run(() => act(id, 'open')))}>Continue</button>
              </div>
            )}
            <Composer
              key={child ?? id}
              draft={child ?? id}
              project={s.project}
              skills={[...((mine && app.skills) || []), ...(child ? [] : [{ name: 'compact', description: '' }])]}
              {...sendWords({ running, child: !!child, steer: !!app.steers[child ?? id], queued: queue.length > 0 })}
              images={!child}
              canBeEmpty={!running && queue.length > 0}
              insert={returned}
              inserted={() => setReturned(undefined)}
              send={(text, images) =>
                conflict.run(async () => {
                  setError('')
                  if (text.trim() === '/compact' && !child) return act(id, 'compact')
                  await sendMessage(id, { text, images, subagent: child })
                })
              }
            >
              {!child && (
                <div class="chips">
                  <Chip open={() => setOpen(true)} label={'Model: ' + model} name="model">
                    {model}
                  </Chip>
                  <Chip open={() => setOpen(true)} label={'Approvals: ' + modeName(mode)} name={mode}>
                    <Icon name="shield" />
                    {modeName(mode)}
                  </Chip>
                  {full !== undefined && (
                    <Chip open={() => setOpen(true)} label={`Context ${full}% full`} name="context">
                      <Ring full={full} />
                      {full}%
                    </Chip>
                  )}
                </div>
              )}
              {running && <IconButton icon="stop" label="Stop" class="stop" onClick={() => attempt(() => act(id, 'stop'))} />}
            </Composer>
          </>
        )}
      </div>

      {open && (
        <Sheet title="Session" close={() => setOpen(false)}>
          <ModelPicker models={project?.models ?? []} value={model} change={(m) => attempt(() => setSession(id, { model: m }))} />
          <ModePicker value={mode} yolo={!!settings?.allowYolo} change={(m) => attempt(() => setSession(id, { mode: m }))} />
          <p class="soft-text">A new model or a break of some minutes sets approvals back to Ask.</p>
          {error && <p class="error">{error}</p>}
          <button
            class="line"
            disabled={running}
            onClick={() => {
              setOpen(false)
              attempt(() => conflict.run(() => act(id, 'compact')))
            }}
          >
            <Icon name="compress" />
            Compact the conversation
          </button>
          <button
            class="line stop"
            disabled={running || elsewhere}
            onClick={() => {
              if (confirm('Delete this session? You cannot get it back.')) {
                attempt(async () => {
                  await deleteSession(id)
                  location.hash = '#/'
                })
              }
            }}
          >
            <Icon name="trash" />
            Delete the session
          </button>
        </Sheet>
      )}
    </main>
  )
}

/** Shows a setting of the session and opens them all. */
const Chip = ({ open, label, name, children }: { open(): void; label: string; name: string; children: preact.ComponentChildren }) => (
  <button type="button" class={'chip ' + name} aria-label={label} title={label} onClick={open}>
    <span>{children}</span>
  </button>
)

/** Scrolls with the text while the user is at the end. */
function Timeline(p: { id: string; items: Item[]; live: boolean; children: preact.ComponentChildren }) {
  const [shown, setShown] = useState(SHOWN)
  const box = useRef<HTMLDivElement>(null)
  const atEnd = useRef(true)
  useLayoutEffect(() => {
    if (atEnd.current) box.current!.scrollTop = box.current!.scrollHeight
  })
  // The box gets smaller, for example for the keyboard or an approval.
  useEffect(() => {
    const b = box.current!
    const watch = new ResizeObserver(() => {
      if (atEnd.current) b.scrollTop = b.scrollHeight
    })
    watch.observe(b)
    return () => watch.disconnect()
  }, [])
  const from = Math.max(0, p.items.length - shown)
  return (
    <div
      class="timeline"
      ref={box}
      onScroll={(e) => {
        const b = e.currentTarget
        atEnd.current = b.scrollHeight - b.scrollTop - b.clientHeight < 60
      }}
    >
      {from > 0 && (
        <button
          class="quiet"
          onClick={() => {
            atEnd.current = false
            setShown(shown + SHOWN)
          }}
        >
          Show earlier messages
        </button>
      )}
      {p.items.slice(from).map((item, n) => (
        <ItemView key={from + n} item={item} session={p.id} live={p.live} />
      ))}
      {p.children}
    </div>
  )
}
