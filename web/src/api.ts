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

async function call(method: string, path: string, body?: unknown): Promise<Response> {
  let res: Response
  try {
    res = await fetch('/api/' + path, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(15_000),
    })
  } catch {
    throw new ApiError(0, 'GoMii does not answer. Check that it is running and that you are on the same network.')
  }
  if (!res.ok) throw new ApiError(res.status, (await res.text()).trim())
  return res
}

export const getState = async (): Promise<State> => (await call('GET', 'state')).json()
export const getProjects = async (): Promise<Project[]> => (await call('GET', 'projects')).json()
export const login = (password: string) => call('POST', 'login', { password })
export const logout = () => call('POST', 'logout')
