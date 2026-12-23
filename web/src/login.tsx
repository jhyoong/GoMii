import { useState } from 'preact/hooks'
import { login } from './api'

export function Login({ done }: { done: () => void }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: Event) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await login(password)
      done()
    } catch (e) {
      setError((e as Error).message)
    }
    setBusy(false)
  }

  return (
    <main class="login">
      <form class="bag" onSubmit={submit}>
        <svg class="knot" viewBox="0 0 160 84" aria-hidden="true">
          <path d="M66 84C70 72 68 66 62 60 36 54 14 34 14 12 14 2 24 0 30 8c10 16 28 28 50 32 22-4 40-16 50-32 6-8 16-6 16 4 0 22-22 42-48 48-6 6-8 12-4 24Z" />
          <path class="tie" d="M61 59h38" />
        </svg>
        <h1>GoMii</h1>
        <p>Your gohome sessions, on your phone.</p>
        <input type="text" name="username" autocomplete="username" value="gomii" hidden />
        <label for="password">Password</label>
        <input
          id="password"
          type="password"
          autocomplete="current-password"
          required
          value={password}
          onInput={(e) => setPassword(e.currentTarget.value)}
          aria-describedby="login-error"
        />
        <p id="login-error" class="error" role="alert">
          {error}
        </p>
        <button disabled={busy}>{busy ? 'Logging in' : 'Log in'}</button>
      </form>
    </main>
  )
}
