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
      <form onSubmit={submit}>
        <svg class="bag" viewBox="0 0 600 780" aria-hidden="true">
          <path d="M279 128C284 112 281 104 274 97 241 90 214 65 214 37 214 25 226 22 234 32 246 52 269 67 296 72h8C331 67 354 52 366 32 374 22 386 25 386 37 386 65 359 90 326 97 319 104 316 112 321 128 334 168 420 176 470 236 530 308 548 420 548 540V3000H52V540C52 420 70 308 130 236 180 176 266 168 279 128Z" />
          <path class="folds" d="M286 134c-8 36-46 52-78 80M296 138c-2 34-20 58-40 84M306 138c4 30 26 50 50 78M314 134c12 32 48 48 76 72" />
          <path class="tie" d="M277 98h46" />
        </svg>
        <h1>GoMii</h1>
        <p>Your gohome sessions</p>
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
