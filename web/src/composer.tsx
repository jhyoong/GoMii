import { useEffect, useRef, useState } from 'preact/hooks'
import { findFiles, upload, type Skill } from './api'
import { IconButton } from './icons'
import { exact } from './text'

const DRAFT = 'gomii-draft-'
const SEARCH_MS = 150

/** A draft survives when iOS ends the app in the background. */
export const readDraft = (key: string) => localStorage.getItem(DRAFT + key) ?? ''
export function writeDraft(key: string, text: string) {
  if (text) localStorage.setItem(DRAFT + key, text)
  else localStorage.removeItem(DRAFT + key)
}

/** The word at the cursor that starts with sign, or undefined. */
export function wordAt(text: string, cursor: number, sign: string): { from: number; word: string } | undefined {
  const from = text.slice(0, cursor).search(/\S+$/)
  if (from < 0 || text[from] !== sign) return undefined
  return { from, word: text.slice(from + 1, cursor) }
}

const TYPES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']

/** gohome does not take HEIC. A browser that can show a picture can also convert it. */
async function convert(file: File): Promise<Blob> {
  if (TYPES.includes(file.type)) return file
  try {
    const picture = await createImageBitmap(file)
    const canvas = document.createElement('canvas')
    canvas.width = picture.width
    canvas.height = picture.height
    canvas.getContext('2d')!.drawImage(picture, 0, 0)
    const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/jpeg', 0.9))
    if (blob) return blob
  } catch {
    // Said below.
  }
  throw new Error('This browser cannot read that picture. Use a PNG, JPEG, GIF or WebP image.')
}

/** Send has one icon for all cases, so the text box says what it does. */
export function sendWords(p: { running: boolean; child: boolean; steer: boolean; queued: boolean }): {
  label: string
  placeholder: string
} {
  const words = !p.running
    ? p.queued
      ? { label: 'Send all', placeholder: 'Message, or send the queue' }
      : { label: 'Send', placeholder: 'Message' }
    : p.steer
      ? { label: 'Queue', placeholder: 'Queue for after this run' }
      : { label: 'Steer', placeholder: 'Steer the run' }
  return p.child ? { ...words, placeholder: 'Message for the subagent' } : words
}

interface Props {
  draft: string // where the text is kept
  project: string
  skills: Skill[]
  label: string // of the button
  placeholder: string
  images: boolean
  /** Something can be sent without any text. */
  canBeEmpty?: boolean
  insert?: string // text to add to the box once
  inserted?(): void
  send(text: string, images: string[]): Promise<void>
  children?: preact.ComponentChildren // chips, and the button to stop
}

export function Composer(p: Props) {
  const [text, setText] = useState(() => readDraft(p.draft))
  const [images, setImages] = useState<{ id: string; url: string }[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [found, setFound] = useState<{ from: number; to: number; names: string[]; sign: string }>()
  const box = useRef<HTMLTextAreaElement>(null)
  const picker = useRef<HTMLInputElement>(null)

  function change(value: string) {
    setText(value)
    writeDraft(p.draft, value)
  }

  useEffect(() => {
    if (!p.insert) return
    change(text ? p.insert + '\n' + text : p.insert)
    p.inserted?.()
  }, [p.insert])

  // The box grows with its text.
  useEffect(() => {
    const b = box.current!
    b.style.height = 'auto'
    b.style.height = b.scrollHeight + 'px'
  }, [text])

  // Names for @ and /.
  const [cursor, setCursor] = useState(0)
  useEffect(() => {
    const at = wordAt(text, cursor, '@')
    const slash = wordAt(text, cursor, '/')
    if (slash?.from === 0) {
      const names = p.skills.map((s) => s.name).filter((n) => n.startsWith(slash.word))
      setFound(names.length ? { from: 0, to: cursor, names, sign: '/' } : undefined)
      return
    }
    if (!at?.word) return setFound(undefined)
    let old = false
    const timer = setTimeout(async () => {
      try {
        const names = await findFiles(p.project, at.word)
        if (!old) setFound(names.length ? { from: at.from, to: cursor, names, sign: '@' } : undefined)
      } catch {
        // Only a help while typing.
      }
    }, SEARCH_MS)
    return () => {
      old = true
      clearTimeout(timer)
    }
  }, [text, cursor])

  function pick(name: string) {
    const word = (found!.sign === '/' ? '/' : '') + name + ' '
    change(text.slice(0, found!.from) + word + text.slice(found!.to))
    setCursor(found!.from + word.length)
    setFound(undefined)
    box.current!.focus()
  }

  async function add(files: Iterable<File>) {
    setBusy(true)
    setError('')
    try {
      for (const f of files) {
        const image = await convert(f)
        const id = await upload(image)
        setImages((all) => [...all, { id, url: URL.createObjectURL(image) }])
      }
    } catch (e) {
      setError((e as Error).message)
    }
    setBusy(false)
  }

  function drop(id: string) {
    URL.revokeObjectURL(images.find((i) => i.id === id)!.url)
    setImages(images.filter((i) => i.id !== id))
  }

  const empty = !text.trim() && images.length === 0 && !p.canBeEmpty
  async function submit(e?: Event) {
    e?.preventDefault()
    if (busy || empty) return
    setBusy(true)
    setError('')
    try {
      await p.send(
        text.trim() ? text : '',
        images.map((i) => i.id),
      )
      images.forEach((i) => URL.revokeObjectURL(i.url))
      setImages([])
      change('')
    } catch (e) {
      setError((e as Error).message)
    }
    setBusy(false)
  }

  return (
    <form class="composer" onSubmit={submit}>
      {error && (
        <p class="error" role="alert">
          {error}
        </p>
      )}
      {found && (
        <ul class="found">
          {found.names.map((n) => (
            <li key={n}>
              <button type="button" class="quiet" onClick={() => pick(n)}>
                {exact(n)}
              </button>
            </li>
          ))}
        </ul>
      )}
      {images.length > 0 && (
        <div class="pictures">
          {images.map((i) => (
            <button type="button" key={i.id} aria-label="Remove this picture" onClick={() => drop(i.id)}>
              <img src={i.url} alt="" />
            </button>
          ))}
        </div>
      )}
      <textarea
        ref={box}
        rows={1}
        aria-label="Message"
        placeholder={p.placeholder}
        value={text}
        readOnly={busy}
        onInput={(e) => {
          change(e.currentTarget.value)
          setCursor(e.currentTarget.selectionEnd)
        }}
        onKeyDown={(e) => {
          // Phones have no other way to make a new line.
          const keyboard = matchMedia('(pointer: fine)').matches
          if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && keyboard) submit(e)
          if (e.key === 'Escape') setFound(undefined)
        }}
        onPaste={(e) => {
          const files = [...(e.clipboardData?.files ?? [])].filter((f) => f.type.startsWith('image/'))
          if (!files.length || !p.images) return
          e.preventDefault()
          add(files)
        }}
      />
      <div class="tools">
        {p.images && (
          <>
            <IconButton icon="image" label="Add a picture" disabled={busy} onClick={() => picker.current!.click()} />
            <input
              ref={picker}
              type="file"
              accept={TYPES.join(',')}
              multiple
              hidden
              onChange={(e) => {
                add([...(e.currentTarget.files ?? [])])
                e.currentTarget.value = ''
              }}
            />
          </>
        )}
        {p.children}
        <IconButton icon="send" label={p.label} type="submit" class="send" disabled={busy || empty} />
      </div>
    </form>
  )
}
