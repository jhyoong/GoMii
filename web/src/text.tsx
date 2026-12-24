import { Lexer, type Token, type Tokens } from 'marked'
import type { ComponentChildren } from 'preact'
import { memo } from 'preact/compat'

// Characters that hide or reorder text: control characters except tab and
// newline, bidi controls, zero-width characters, tags and odd spaces.
const HIDDEN =
  /[\u0000-\u0008\u000b-\u001f\u007f-\u009f\u00a0\u00ad\u034f\u061c\u115f\u1160\u17b4\u17b5\u180b-\u180e\u2000-\u200f\u2028-\u202f\u205f-\u206f\u3000\u3164\ufe00-\ufe0f\ufeff\uffa0\ufff9-\ufffb]|[\u{e0000}-\u{e0fff}]/gu

const code = (c: string) => '\\u' + c.codePointAt(0)!.toString(16).padStart(4, '0')

/** Text from a model or a tool, with everything invisible made visible. */
export function Exact({ text }: { text: string }) {
  const out: ComponentChildren[] = []
  let from = 0
  for (const m of text.matchAll(HIDDEN)) {
    out.push(text.slice(from, m.index), <mark>{code(m[0])}</mark>)
    from = m.index + m[0].length
  }
  return (
    <bdi dir="ltr">
      {out}
      {text.slice(from)}
    </bdi>
  )
}

/** The same for places that take a string only. */
export const exact = (text: string) => text.replace(HIDDEN, code)

/** Only links that open a page. javascript: and data: stay text. */
export function safeURL(href: string): string | undefined {
  try {
    const url = new URL(href)
    return ['http:', 'https:', 'mailto:'].includes(url.protocol) ? url.href : undefined
  } catch {
    return undefined
  }
}

// The lexer gives a tree, and the tree becomes elements. No HTML text is made
// on the way, so there is nothing to clean: HTML from the model shows as text.
function inline(tokens: Token[] = []): ComponentChildren {
  return tokens.map((token) => {
    const t = token as Tokens.Generic
    switch (t.type) {
      case 'strong':
        return <strong>{inline(t.tokens)}</strong>
      case 'em':
        return <em>{inline(t.tokens)}</em>
      case 'del':
        return <del>{inline(t.tokens)}</del>
      case 'codespan':
        return <code>{t.text}</code>
      case 'br':
        return <br />
      case 'link':
        return <Link href={t.href}>{inline(t.tokens)}</Link>
      case 'image': // never loaded: the address could carry data out
        return <Link href={t.href}>{'Image: ' + (t.text || t.href)}</Link>
      case 'escape':
        return t.text
      case 'text':
        return t.tokens ? inline(t.tokens) : unescape(t.text)
    }
    return t.raw
  })
}

/** Shows where a link goes, since its text can say something else. */
function Link({ href, children }: { href: string; children: ComponentChildren }) {
  const url = safeURL(href)
  if (!url) return <>{children}</>
  return (
    <a href={url} title={url} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  )
}

const ENTITIES: Record<string, string> = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&amp;': '&' }
const unescape = (s: string) => s.replace(/&(lt|gt|quot|#39|amp);/g, (e) => ENTITIES[e])

function blocks(tokens: Token[] = []): ComponentChildren {
  return tokens.map((token) => {
    const t = token as Tokens.Generic
    switch (t.type) {
      case 'space':
      case 'def':
        return null
      case 'heading':
        return (
          <p class="heading" role="heading" aria-level={Math.min(t.depth + 2, 6)}>
            {inline(t.tokens)}
          </p>
        )
      case 'paragraph':
        return <p>{inline(t.tokens)}</p>
      case 'text':
        return t.tokens ? inline(t.tokens) : unescape(t.text)
      case 'code':
        return (
          <pre>
            <code>{t.text}</code>
          </pre>
        )
      case 'blockquote':
        return <blockquote>{blocks(t.tokens)}</blockquote>
      case 'hr':
        return <hr />
      case 'list': {
        const items = (t as unknown as Tokens.List).items.map((i) => (
          <li>
            {i.task && <input type="checkbox" checked={!!i.checked} disabled />}
            {blocks(i.tokens.filter((x) => x.type !== 'checkbox'))}
          </li>
        ))
        return t.ordered ? <ol start={Number(t.start) || 1}>{items}</ol> : <ul>{items}</ul>
      }
      case 'table': {
        const table = t as unknown as Tokens.Table
        return (
          <div class="wide" tabIndex={0}>
            <table>
              <thead>
                <tr>
                  {table.header.map((c) => (
                    <th>{inline(c.tokens)}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.rows.map((row) => (
                  <tr>
                    {row.map((c) => (
                      <td>{inline(c.tokens)}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      }
    }
    return <p>{t.raw}</p>
  })
}

export const Markdown = memo(({ text }: { text: string }) => <div class="markdown">{blocks(new Lexer().lex(text))}</div>)
