import { memo } from 'preact/compat'
import { useState } from 'preact/hooks'
import { editQueue, imageURL, type Queued } from './api'
import { Icon, type IconName } from './icons'
import { Exact, exact, Markdown } from './text'
import { fields, toolLine, toolState } from './tools'
import type { Item, Tool } from './transcript'

export const ItemView = memo(({ item, session, live }: { item: Item; session: string; live: boolean }) => {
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
      return item.text.trim() ? <Markdown text={item.text} /> : null
    case 'thinking':
      return (
        <details class="call-line">
          <summary>
            <Icon name="thought" />
            <span class="what">Thinking</span>
            <Icon name="chevron" />
          </summary>
          <p class="thought">{item.text}</p>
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

const STATES: Record<ReturnType<typeof toolState>, IconName | undefined> = {
  failed: 'cross',
  done: 'check',
  'did not run': 'dash',
  running: 'spinner',
  next: undefined,
}

function ToolView({ tool, session, live }: { tool: Tool; session: string; live: boolean }) {
  const { icon, name, line } = toolLine(tool)
  const state = toolState(tool, live)
  const mark = STATES[state]
  const all = fields(tool.input) ?? [['input', tool.input] as [string, unknown]]
  return (
    <details class={'call-line ' + state.replaceAll(' ', '-')}>
      <summary>
        <Icon name={icon} label={exact(tool.name)} />
        {name && <strong>{name}</strong>}
        <span class="what code">{line}</span>
        {mark && <Icon name={mark} label={state} />}
      </summary>
      <p class="tool-name">
        <Exact text={tool.name} />
      </p>
      {tool.child && (
        <a class="button soft" href={`#/s/${encodeURIComponent(session)}/${encodeURIComponent(tool.child)}`}>
          Open the subagent
        </a>
      )}
      {all.map(([name, value]) => (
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
export function Pending({ steer, queue, running, session }: { steer?: string; queue: Queued[]; running: boolean; session: string }) {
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
