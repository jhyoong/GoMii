import { useState } from 'preact/hooks'
import { ApiError, logout, type Project } from './api'

export function Sessions({ projects, loggedOut }: { projects: Project[]; loggedOut: () => void }) {
  const [error, setError] = useState('')

  async function leave() {
    try {
      await logout()
      loggedOut()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) return loggedOut()
      setError((e as Error).message)
    }
  }

  return (
    <main class="sessions">
      <header>
        <h1>Sessions</h1>
        <button class="quiet" onClick={leave}>
          Log out
        </button>
      </header>
      {error && (
        <p class="error" role="alert">
          {error}
        </p>
      )}
      {projects.length === 0 && (
        <p>
          No projects yet. Add folders to <code>projects</code> in <code>~/.gomii/config.json</code>, then restart GoMii.
        </p>
      )}
      {projects.map((p) => (
        <section key={p.path}>
          <h2>{p.name}</h2>
          <p class="path">{p.path}</p>
          <p>This version cannot open gohome sessions yet.</p>
        </section>
      ))}
    </main>
  )
}
