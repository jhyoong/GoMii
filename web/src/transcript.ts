// The chat, built from a snapshot of the session and the events after it. Both
// ways must give the same chat: see transcript.test.ts.
import type { Image, Message, Snapshot, Usage } from './api'

export type Item =
  | { kind: 'user'; text: string; images: Image[]; skills: string[] }
  | { kind: 'text'; text: string }
  | { kind: 'thinking'; text: string }
  | Tool
  | { kind: 'note'; text: string; bad?: boolean }

export interface Tool {
  kind: 'tool'
  id: string
  name: string
  input: string
  started?: boolean
  result?: string
  failed?: boolean
  images: Image[]
  child?: string // the session of a subagent
}

export interface Chat {
  items: Item[]
  doing: string // what the agent does now, or ''
  usage: Usage
}

/** The chats of a session and its subagents, by session. */
export type Chats = Record<string, Chat>

/** An event of gohome (kind) or of GoMii (type). */
export interface Event {
  kind?: string
  type?: string
  session?: string
  session_id?: string
  sessionID?: string
  parentSessionID?: string
  text?: string
  textDelta?: string
  thinkingDelta?: string
  toolCallID?: string
  toolName?: string
  inputJSON?: string
  result?: { toolUseID: string; content?: string; isError?: boolean }
  usage?: Usage
  images?: Image[]
  steerText?: string
  notice?: string
  errMessage?: string
  stopReason?: string
  outcome?: string
  error?: string
  compactBefore?: number
  compactAfter?: number
  retryAttempt?: number
  endReason?: string
}

export const tokens = (u: Usage) =>
  (u.inputTokens ?? 0) + (u.outputTokens ?? 0) + (u.cacheReadTokens ?? 0) + (u.cacheWriteTokens ?? 0)

const cutOff = (reason?: string): Item[] =>
  reason === 'max_tokens' || reason === 'length'
    ? [{ kind: 'note', text: 'The reply was cut off: the model reached its output limit.', bad: true }]
    : []

function fromMessages(messages: Message[]): Item[] {
  const items: Item[] = []
  for (const m of messages) {
    if (m.role === 'user') {
      const text = m.content.filter((b) => b.kind === 'text' && b.text).map((b) => b.text)
      const images = m.content.filter((b) => b.kind === 'image').flatMap((b) => b.images ?? [])
      const skills = m.content.filter((b) => b.kind === 'skill').map((b) => b.text ?? '')
      items.push({ kind: 'user', text: text.join('\n'), images, skills })
      continue
    }
    for (const b of m.content) {
      if ((b.kind === 'text' || b.kind === 'thinking') && b.text) items.push({ kind: b.kind, text: b.text })
      if (b.kind === 'tool_use') {
        items.push({ kind: 'tool', id: b.toolUseId ?? '', name: b.toolName ?? '', input: b.inputJson ?? '', images: [] })
      }
      if (b.kind === 'tool_result') finish(items, b.toolUseId ?? '', b.resultText ?? '', !!b.isError, b.images ?? [])
    }
    items.push(...cutOff(m.stopReason))
  }
  return items
}

/** The newest open call with this ID: a model server can use an ID twice. */
const open = (items: Item[], id: string) =>
  items.findLastIndex((i) => i.kind === 'tool' && i.id === id && i.result === undefined)

/** Puts a result into the call it belongs to. It changes items. */
function finish(items: Item[], id: string, result: string, failed: boolean, images: Image[]) {
  const n = open(items, id)
  if (n >= 0) items[n] = { ...(items[n] as Tool), result, failed, images }
}

export function fromSnapshot(s: Snapshot): Chats {
  const chats: Chats = { [s.id]: { items: fromMessages(s.messages), doing: '', usage: s.usage ?? {} } }
  for (const a of s.subagents) chats[a.id] = { items: fromMessages(a.messages), doing: '', usage: {} }
  for (const a of s.subagents) {
    for (const call of a.parentToolUseIDs) {
      for (const chat of Object.values(chats)) {
        const n = chat.items.findIndex((i) => i.kind === 'tool' && i.id === call && i.name === 'subagent' && !i.child)
        if (n >= 0) {
          chat.items[n] = { ...(chat.items[n] as Tool), child: a.id }
          break
        }
      }
    }
  }
  return chats
}

const task = (input: string) => {
  try {
    const { task } = JSON.parse(input)
    return typeof task === 'string' ? task : ''
  } catch {
    return ''
  }
}

const k = (n = 0) => (n < 1000 ? String(n) : (n / 1000).toFixed(1) + 'k')

/** Returns the chats after one more event. root is the main session. */
export function apply(chats: Chats, root: string, e: Event): Chats {
  const id = e.sessionID ?? e.session_id ?? e.session ?? ''
  if (e.kind === 'session_started') return startChild(chats, e, id)
  const chat = chats[id]
  if (!chat) return chats // another session
  const next = (change: Partial<Chat>): Chats => ({ ...chats, [id]: { ...chat, ...change } })
  const add = (item: Item, doing = chat.doing) => next({ items: [...chat.items, item], doing })
  const grow = (kind: 'text' | 'thinking', text: string, doing: string) => {
    const last = chat.items.at(-1)
    if (last?.kind !== kind) return add({ kind, text }, doing)
    return next({ items: [...chat.items.slice(0, -1), { kind, text: last.text + text }], doing })
  }

  switch (e.kind ?? e.type) {
    case 'user_message':
      return add({ kind: 'user', text: e.text ?? '', images: [], skills: [] }, 'Sending')
    case 'steer_delivered':
      return add({ kind: 'user', text: e.steerText ?? '', images: e.images ?? [], skills: [] })
    case 'user_images': {
      const n = chat.items.findLastIndex((i) => i.kind === 'user')
      return n < 0 ? chats : next({ items: chat.items.with(n, { ...(chat.items[n] as Item & { kind: 'user' }), images: e.images ?? [] }) })
    }
    case 'sending':
      return next({ doing: 'Waiting for the model' })
    case 'compacting':
      return next({ doing: 'Compacting' })
    case 'token_delta':
      return grow('text', e.textDelta ?? '', 'Writing')
    case 'thinking_delta':
      return grow('thinking', e.thinkingDelta ?? '', 'Thinking')
    case 'tool_call_done':
      return add({ kind: 'tool', id: e.toolCallID ?? '', name: e.toolName ?? '', input: e.inputJSON ?? '', images: [] })
    case 'tool_started': {
      const n = open(chat.items, e.toolCallID ?? '')
      const doing = 'Running ' + (e.toolName ?? 'a tool')
      return n < 0 ? next({ doing }) : next({ doing, items: chat.items.with(n, { ...(chat.items[n] as Tool), started: true }) })
    }
    case 'tool_result': {
      const items = [...chat.items]
      finish(items, e.result?.toolUseID ?? '', e.result?.content ?? '', !!e.result?.isError, [])
      return next({ items })
    }
    case 'turn_done': {
      const note = cutOff(e.stopReason)
      return note.length ? add(note[0]) : chats
    }
    case 'usage_updated':
      return next({ usage: e.usage ?? {} })
    case 'compacted':
      return next({
        items: [...chat.items, { kind: 'note', text: `Compacted: about ${k(e.compactBefore)} tokens are now ${k(e.compactAfter)}.` }],
        usage: { inputTokens: Math.max(tokens(chat.usage) - (e.compactBefore ?? 0) + (e.compactAfter ?? 0), e.compactAfter ?? 0) },
      })
    case 'retrying':
      return next({ doing: `Trying again (${e.retryAttempt})` })
    case 'notice':
      return add({ kind: 'note', text: e.notice ?? '' })
    case 'error':
      // For the main session run_end says the same.
      return id === root ? chats : add({ kind: 'note', text: e.errMessage ?? 'The subagent failed.', bad: true })
    case 'rewound': {
      const n = chat.items.findLastIndex((i) => i.kind === 'user')
      return next({ items: chat.items.slice(0, Math.max(n, 0)), doing: '' })
    }
    case 'session_ended':
      return next({ doing: '' })
    case 'run_end':
      return endRun(chats, id, e)
  }
  return chats
}

function startChild(chats: Chats, e: Event, id: string): Chats {
  const parent = chats[e.parentSessionID ?? '']
  if (!parent) return chats
  const n = open(parent.items, e.toolCallID ?? '')
  const call = parent.items[n] as Tool | undefined
  const old = chats[id] ?? { items: [], doing: '', usage: {} }
  const doing = 'Waiting for the model'
  // After a park the same call starts again. Its task is in the chat already.
  if (!call || call.child === id) return { ...chats, [id]: { ...old, doing } }
  return {
    ...chats,
    [e.parentSessionID!]: { ...parent, items: parent.items.with(n, { ...call, child: id }) },
    [id]: { ...old, doing, items: [...old.items, { kind: 'user', text: task(call.input), images: [], skills: [] }] },
  }
}

const ends: Record<string, string> = {
  cancelled: 'Stopped.',
  denied: 'You denied the call, and the run ended.',
  parked: 'Parked. The call waits until you continue.',
}

function endRun(chats: Chats, id: string, e: Event): Chats {
  const out: Chats = {}
  for (const [key, chat] of Object.entries(chats)) out[key] = chat.doing ? { ...chat, doing: '' } : chat
  const failed = e.outcome === 'error'
  const text = failed ? e.error || 'The run failed.' : ends[e.outcome ?? '']
  // After a rewound message there is nothing to say: it is back in the input box.
  if (text && (failed || chats[id].doing)) out[id] = { ...out[id], items: [...out[id].items, { kind: 'note', text, bad: failed }] }
  return out
}

