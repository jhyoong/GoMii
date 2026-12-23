export interface State {
  process: string
  lastEvent: string
}

export interface Project {
  path: string
  name: string
}

/** status 0 means GoMii could not be reached. The message can be shown as it is. */
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

// Every change needs this key next to the cookie. Browsers keep localStorage per
// port, but send the cookie to all HTTPS ports of the host.
const KEY = 'gomii-key'
export const hasKey = () => localStorage.getItem(KEY) !== null

async function call(method: string, path: string, body?: unknown): Promise<Response> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const key = localStorage.getItem(KEY)
  if (key) headers['X-GoMii-Key'] = key
  let res: Response
  try {
    res = await fetch('/api/' + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(15_000),
    })
  } catch {
    throw new ApiError(0, 'GoMii does not answer. Check that it is running and that you are on the same network.')
  }
  if (res.status === 401) localStorage.removeItem(KEY)
  if (!res.ok) throw new ApiError(res.status, (await res.text()).trim())
  return res
}

export const getState = async (): Promise<State> => (await call('GET', 'state')).json()
export const getProjects = async (): Promise<Project[]> => (await call('GET', 'projects')).json()

export async function login(password: string) {
  const { key } = await (await call('POST', 'login', { password })).json()
  localStorage.setItem(KEY, key)
}

export async function logout() {
  await call('POST', 'logout')
  localStorage.removeItem(KEY)
}
