import { useEffect, useState } from 'preact/hooks'
import type { ApiError, Mode, Model } from './api'
import { Icon } from './icons'

export const Offline = () => (
  <p class="no-connection" role="status">
    <Icon name="offline" />
    Not connected. Trying again.
  </p>
)

export const Back = ({ href, label }: { href: string; label: string }) => (
  <a class="only-icon back" href={href} aria-label={label} title={label}>
    <Icon name="back" />
  </a>
)

/** Shows itself only when loading takes a while. */
export function Loading() {
  const [late, setLate] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), 400)
    return () => clearTimeout(timer)
  }, [])
  return <p class="soft-text">{late ? 'Loading' : ''}</p>
}

export function Failed({ error, loggedOut }: { error: ApiError; loggedOut(): void }) {
  const login = error.status === 401
  useEffect(() => {
    if (login) loggedOut()
  }, [login])
  if (login) return null
  return (
    <main class="page">
      <p class="error" role="alert">
        {error.message}
      </p>
      <a class="button" href="#/">
        All sessions
      </a>
    </main>
  )
}

export function ModelPicker({ models, value, change }: { models: Model[]; value: string; change(name: string): void }) {
  return (
    <label>
      Model
      <span class="select">
        <select value={value} onChange={(e) => change(e.currentTarget.value)}>
          {!models.some((m) => m.name === value) && <option value={value}>{value} (not in the settings)</option>}
          {models.map((m) => (
            <option key={m.name}>{m.name}</option>
          ))}
        </select>
        <Icon name="chevron" />
      </span>
    </label>
  )
}

const MODES: { mode: Mode; name: string; what: string }[] = [
  { mode: 'ask', name: 'Ask', what: 'You approve each call that no rule allows.' },
  { mode: 'auto', name: 'Auto', what: 'A model approves safe calls. You approve the rest.' },
  { mode: 'yolo', name: 'Yolo', what: 'Nearly everything runs without asking.' },
]

export const modeName = (mode: Mode) => MODES.find((m) => m.mode === mode)?.name ?? mode

export function ModePicker({ value, yolo, change }: { value: Mode; yolo: boolean; change(mode: Mode): void }) {
  return (
    <fieldset class="modes">
      <legend>Approvals</legend>
      {MODES.filter((m) => yolo || m.mode !== 'yolo').map((m) => (
        <label class="option" key={m.mode}>
          <input type="radio" name="mode" checked={value === m.mode} onChange={() => change(m.mode)} />
          <span>
            <strong>{m.name}</strong>
            <small>{m.what}</small>
          </span>
        </label>
      ))}
    </fieldset>
  )
}
