export interface Skill {
  name: string
  description: string
}

export interface ApprovalRequest {
  type: 'approval_request'
  tool: string
  summary: string
  input: unknown
  needs_sudo_password: boolean
  password_only: boolean
  auto_reason: string
  auto_error: string
  dir: string
  suggested_pattern: string
  can_allow_always: boolean
}

export interface Question {
  label: string
  question: string
  options: { label: string; description: string }[] | null
  multiple: boolean
}

export interface QuestionRequest {
  type: 'question_request'
  questions: Question[]
}

export interface Prompt {
  id: string
  session: string
  request: ApprovalRequest | QuestionRequest
}

export interface Queued {
  id: string
  text: string
  images?: string[]
}

export type Mode = 'ask' | 'auto' | 'yolo'

/** What GoMii's one gohome process does. */
export interface State {
  process: 'none' | 'starting' | 'idle' | 'running' | 'waiting' | 'closing'
  session?: string
  model?: string
  mode?: Mode
  contextWindow?: number
  skills?: Skill[]
  prompt?: Prompt
  steers: Record<string, string>
  queue: Record<string, Queued[]>
  returned: Record<string, string>
  error?: string
}

export interface Model {
  name: string
  contextWindow: number
}

export interface Project {
  path: string
  name: string
  models: Model[]
  defaultModel: string
  error?: string
}

export interface Projects {
  projects: Project[]
  allowYolo: boolean
  https: boolean
}

export interface Listed {
  id: string
  title: string
  lastActive: string
  parked: boolean
  live: boolean
  lockMode?: 'foreground' | 'background'
}

export interface Group {
  project: string
  total: number
  sessions: Listed[]
}

export interface Usage {
  inputTokens?: number
  outputTokens?: number
  cacheReadTokens?: number
  cacheWriteTokens?: number
}

export interface Image {
  path: string
  width: number
  height: number
}

export interface Block {
  kind: string
  text?: string
  toolUseId?: string
  toolName?: string
  inputJson?: string
  resultText?: string
  isError?: boolean
  images?: Image[]
}

export interface Message {
  role: 'user' | 'assistant' | 'tool'
  content: Block[]
  stopReason?: string
}

export interface Subagent {
  id: string
  parentToolUseIDs: string[]
  messages: Message[]
}

/** A session as it was at the event lastEvent. The state is of appEvent. */
export interface Snapshot {
  id: string
  project: string
  model: string
  state: 'running' | 'parked' | 'finished' | 'lost' | 'open'
  usage: Usage
  messages: Message[]
  subagents: Subagent[]
  lastEvent: string
  app: State
  appEvent: string
  nextMode: Mode | ''
}

/** status 0 means GoMii could not be reached. The message can be shown as it is. */
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public code = '',
  ) {
    super(message)
  }
}

// Every change needs this key next to the cookie. Browsers keep localStorage per
// port, but send the cookie to all HTTPS ports of the host.
const KEY = 'gomii-key'
export const hasKey = () => localStorage.getItem(KEY) !== null

const GET_MS = 30_000
const CHANGE_MS = 90_000 // starting gohome can take a while
export const RETRY_MS = [500, 2000, 5000]

async function call(method: string, path: string, body?: unknown, request?: string): Promise<Response> {
  const headers: Record<string, string> = {}
  if (request) headers['X-GoMii-Request'] = request
  const key = localStorage.getItem(KEY)
  if (key) headers['X-GoMii-Key'] = key
  const raw = body instanceof Blob
  if (body !== undefined && !raw) headers['Content-Type'] = 'application/json'
  let res: Response
  let text = ''
  try {
    res = await fetch('/api/' + path, {
      method,
      headers,
      body: body === undefined ? undefined : raw ? body : JSON.stringify(body),
      signal: AbortSignal.timeout(method === 'GET' ? GET_MS : CHANGE_MS),
    })
    if (!res.ok) text = (await res.text()).trim()
  } catch {
    throw new ApiError(0, 'GoMii does not answer. Check that it is running and that you are on the same network.')
  }
  if (res.status === 401) localStorage.removeItem(KEY)
  if (!res.ok) throw new ApiError(res.status, text, res.headers.get('X-GoMii-Code') ?? '')
  return res
}

const get = async <T>(path: string): Promise<T> => {
  try {
    return await (await call('GET', path)).json()
  } catch (e) {
    if (e instanceof ApiError) throw e
    throw new ApiError(0, 'The connection was lost.')
  }
}

/** The server runs a request with a known ID only once, so this can send it again. */
async function change<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
  for (let attempt = 0; ; attempt++) {
    try {
      const res = await call(method, path, body, id)
      return res.status === 204 ? (undefined as T) : await res.json()
    } catch (e) {
      const lost = !(e instanceof ApiError) || e.status === 0
      if (!lost || attempt === RETRY_MS.length) throw e
      await new Promise((r) => setTimeout(r, RETRY_MS[attempt]))
    }
  }
}

const at = (id: string, rest = '') => 'sessions/' + encodeURIComponent(id) + rest

export const getState = () => get<State & { lastEvent: string }>('state')
export const getProjects = () => get<Projects>('projects')
export const getSessions = (limit: number) => get<Group[]>('sessions?limit=' + limit)
export const getSession = (id: string) => get<Snapshot>(at(id))
export const findFiles = (project: string, q: string) =>
  get<string[]>('files?project=' + encodeURIComponent(project) + '&q=' + encodeURIComponent(q))
export const imageURL = (session: string, image: Image) =>
  '/api/' + at(session, '/images/' + encodeURIComponent(image.path.split('/').at(-1)!))

export const createSession = (body: { project: string; model: string; mode: Mode; text: string; images: string[] }) =>
  change<{ id: string }>('POST', 'sessions', body)
export const sendMessage = (id: string, body: { text: string; images?: string[]; subagent?: string }) =>
  change<{ result: 'sent' | 'steered' | 'queued' }>('POST', at(id, '/messages'), body)
export const act = (id: string, what: 'open' | 'stop' | 'park' | 'compact') => change('POST', at(id, '/' + what))
export const takeReturned = async (id: string) => (await change<{ text: string }>('POST', at(id, '/returned'))).text
export const setSession = (id: string, body: { model?: string; mode?: Mode }) => change('PATCH', at(id), body)
export const deleteSession = (id: string) => change('DELETE', at(id))
export const editQueue = (session: string, messages: Queued[]) => change('PUT', 'queue', { session, messages })
export const upload = async (image: Blob) => (await change<{ id: string }>('POST', 'images', image)).id

export interface Answer {
  decision?: 'allow' | 'allow_always' | 'deny' | 'deny_steer' | 'deny_stop'
  pattern?: string
  allowBroad?: boolean
  content?: string
  sudoPassword?: string
  answers?: { selected: string[]; text: string }[]
}
export const answerPrompt = (id: string, answer: Answer) => change('POST', 'prompts/' + encodeURIComponent(id), answer)

export async function login(password: string) {
  const { key } = await (await call('POST', 'login', { password })).json()
  localStorage.setItem(KEY, key)
}

export async function logout() {
  await call('POST', 'logout')
  localStorage.removeItem(KEY)
}
