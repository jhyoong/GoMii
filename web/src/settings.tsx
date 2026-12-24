import { useState } from 'preact/hooks'
import { logout } from './api'
import { Icon } from './icons'
import { Sheet } from './sheet'
import { readTheme, setTheme, THEMES } from './theme'

export function AppSettings({ close, loggedOut }: { close(): void; loggedOut(): void }) {
  const [theme, setShown] = useState(readTheme)
  const [error, setError] = useState('')

  async function leave() {
    setError('')
    try {
      await logout()
      loggedOut()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <Sheet title="Settings" close={close}>
      <fieldset>
        <legend>Theme on this device</legend>
        <div class="themes">
          {THEMES.map((t) => (
            <button
              type="button"
              key={t.id}
              aria-pressed={theme === t.id}
              onClick={() => {
                setTheme(t.id)
                setShown(t.id)
              }}
            >
              <span class="sample" data-theme={t.id} aria-hidden="true">
                <i />
                <i />
                <i />
              </span>
              {t.name}
            </button>
          ))}
        </div>
      </fieldset>
      <button class="line" onClick={leave}>
        <Icon name="logout" />
        Log out
      </button>
      {error && (
        <p class="error" role="alert">
          {error}
        </p>
      )}
    </Sheet>
  )
}
