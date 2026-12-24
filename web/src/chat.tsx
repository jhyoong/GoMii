import { memo } from 'preact/compat'
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import {
  act,
  deleteSession,
  editQueue,
  getProjects,
  getSession,
  imageURL,
  sendMessage,
  setSession,
  takeReturned,
  type Mode,
  type Projects,
  type Queued,
  type Snapshot,
  type State,
} from './api'
import { Composer } from './composer'
import { useConflict } from './conflict'
import { number, useLive } from './live'
import { Failed, Loading, ModelPicker, ModePicker, Offline } from './parts'
import { PromptSheet } from './prompt'
import { Exact, exact, Markdown } from './text'
import { apply, fromSnapshot, tokens, type Chats, type Item, type Tool } from './transcript'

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
    running && !!child && Object.values(chats).some((c) => c.items.some((i) => i.kind === 'tool' && i.child === child && i.result === undefined))

  // The text of a cancelled message. The first browser that asks gets it.
  const waiting = !!app.returned[id]
  useEffect(() => {
    if (!waiting || child || elsewhere || document.visibilityState !== 'visible') return
    takeReturned(id).then((text) => text && setReturned(text), () => {})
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
      {!online && <Offline />}
      <header>
        <a class="back" href={child ? '#/s/' + encodeURIComponent(id) : '#/'}>
          {child ? 'Main chat' : 'Sessions'}
        </a>
        <h1>{title}</h1>
      </header>
      {app.prompt && !mine && (
        <a class="tie" href={'#/s/' + encodeURIComponent(app.session!)}>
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
              <div class="tie">
                <p>A call waits for your answer.</p>
                <button onClick={() => attempt(() => conflict.run(() => act(id, 'open')))}>Continue</button>
              </div>
            )}
            <Composer
              key={child ?? id}
              draft={child ?? id}
              project={s.project}
              skills={[...((mine && app.skills) || []), ...(child ? [] : [{ name: 'compact', description: '' }])]}
              label={!running ? (queue.length ? 'Send all' : 'Send') : app.steers[child ?? id] ? 'Queue' : 'Steer'}
              placeholder={child ? 'Message for the subagent' : running ? 'Message for the run' : 'Message'}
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
              {running && (
                <button type="button" class="soft stop" onClick={() => attempt(() => act(id, 'stop'))}>
                  Stop
                </button>
              )}
            </Composer>
          </>
        )}
        {!child && (
          <button class="status" onClick={() => setOpen(true)}>
            <span>{model}</span>
            <span class={mode === 'yolo' ? 'danger' : ''}>{mode}</span>
            {full !== undefined && <span>{full}% full</span>}
          </button>
        )}
      </div>

      {open && (
        <Settings close={() => setOpen(false)}>
          <ModelPicker
            models={project?.models ?? []}
            value={model}
            change={(m) => attempt(() => setSession(id, { model: m }))}
          />
          <ModePicker value={mode} yolo={!!settings?.allowYolo} change={(m) => attempt(() => setSession(id, { mode: m }))} />
          <p class="soft-text">A new model or a break of some minutes sets approvals back to Ask.</p>
          {error && <p class="error">{error}</p>}
          <button
            class="soft"
            disabled={running}
            onClick={() => {
              setOpen(false)
              attempt(() => conflict.run(() => act(id, 'compact')))
            }}
          >
            Compact the conversation
          </button>
          <button
            class="soft stop"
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
            Delete the session
          </button>
        </Settings>
      )}
    </main>
  )
}

function Settings({ close, children }: { close(): void; children: preact.ComponentChildren }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => dialog.current!.showModal(), [])
  return (
    <dialog ref={dialog} aria-label="Session settings" onClose={close} onClick={(e) => e.target === dialog.current && close()}>
      <div class="settings">
        {children}
        <button onClick={close}>Close</button>
      </div>
    </dialog>
  )
}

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

const ItemView = memo(({ item, session, live }: { item: Item; session: string; live: boolean }) => {
  switch (item.kind) {
    case 'user':
      return (
        <div class="user">
          {item.skills.map((s) => (
            <p class="soft-text">Skill: {exact(s)}</p>
          ))}
          <p>{item.text}</p>
          <Pictures images={item.images} session={session} />
        </div>
      )
    case 'text':
      return <Markdown text={item.text} />
    case 'thinking':
      return (
        <details class="thinking">
          <summary>Thinking</summary>
          <p>{item.text}</p>
        </details>
      )
    case 'note':
      return <p class={item.bad ? 'error' : 'soft-text'}>{exact(item.text)}</p>
    case 'tool':
      return <ToolView tool={item} session={session} live={live} />
  }
})

const Pictures = ({ images, session }: { images: { path: string; width: number; height: number }[]; session: string }) => (
  <>
    {images.map((i) => (
      <a href={imageURL(session, i)} target="_blank" rel="noopener">
        <img src={imageURL(session, i)} width={i.width} height={i.height} loading="lazy" alt="Picture" />
      </a>
    ))}
  </>
)

/** The fields of a call, or undefined when its input is not an object. */
function fields(input: string): [string, unknown][] | undefined {
  try {
    const v = JSON.parse(input)
    return v && typeof v === 'object' ? Object.entries(v) : undefined
  } catch {
    return undefined
  }
}

function ToolView({ tool, session, live }: { tool: Tool; session: string; live: boolean }) {
  const all = fields(tool.input)
  const main = all?.find(([name]) => ['command', 'path', 'url', 'query', 'task', 'pattern'].includes(name))
  const questions = all?.find(([name]) => name === 'questions')?.[1]
  const asked = Array.isArray(questions) ? questions[0]?.question : undefined
  const line = [main?.[1], asked].find((v) => typeof v === 'string') ?? tool.input
  const state =
    tool.result !== undefined ? (tool.failed ? 'failed' : 'done') : !live ? 'did not run' : tool.started ? 'running' : 'next'
  return (
    <details class="tool">
      <summary>
        <span class={'state ' + state.replaceAll(' ', '-')} role="img" aria-label={state} />
        <strong>{exact(tool.name)}</strong> <span class="line">{exact(line.slice(0, 200))}</span>
      </summary>
      {tool.child && (
        <a class="button soft" href={`#/s/${encodeURIComponent(session)}/${encodeURIComponent(tool.child)}`}>
          Open the subagent
        </a>
      )}
      {(all ?? [['input', tool.input] as [string, unknown]]).map(([name, value]) => (
        <>
          <p class="soft-text">{exact(name)}</p>
          <pre>
            <Exact text={typeof value === 'string' ? value : JSON.stringify(value, null, 2)} />
          </pre>
        </>
      ))}
      {tool.result !== undefined && (
        <>
          <p class="soft-text">result</p>
          <pre>
            <Exact text={tool.result || 'Nothing'} />
          </pre>
        </>
      )}
      <Pictures images={tool.images} session={session} />
    </details>
  )
}

/** What the model has not read yet. */
function Pending({ steer, queue, running, session }: { steer?: string; queue: Queued[]; running: boolean; session: string }) {
  const [editing, setEditing] = useState<string>()
  const [text, setText] = useState('')
  const put = (messages: Queued[]) => {
    setEditing(undefined)
    editQueue(session, messages).catch(() => {}) // the queue stays as it is shown
  }
  return (
    <>
      {steer && (
        <div class="user pending">
          <p>{steer}</p>
          <p class="soft-text">The agent reads this after its current step.</p>
        </div>
      )}
      {queue.map((q) => (
        <div class="user pending" key={q.id}>
          {editing === q.id ? (
            <textarea rows={3} aria-label="Queued message" value={text} onInput={(e) => setText(e.currentTarget.value)} />
          ) : (
            <p>
              {q.text}
              {q.images?.length ? ` (${q.images.length} pictures)` : ''}
            </p>
          )}
          <p class="soft-text">{running ? 'Goes out when the run is done.' : 'Not sent. Goes out with your next message.'}</p>
          <div class="row small">
            {editing === q.id ? (
              <button class="quiet" onClick={() => put(queue.map((x) => (x.id === q.id ? { ...x, text } : x)))}>
                Save
              </button>
            ) : (
              <button
                class="quiet"
                onClick={() => {
                  setEditing(q.id)
                  setText(q.text)
                }}
              >
                Edit
              </button>
            )}
            <button class="quiet stop" onClick={() => put(queue.filter((x) => x.id !== q.id))}>
              Remove
            </button>
          </div>
        </div>
      ))}
    </>
  )
}
