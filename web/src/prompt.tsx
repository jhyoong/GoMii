import { useEffect, useRef, useState } from 'preact/hooks'
import { answerPrompt, ApiError, type Answer, type ApprovalRequest, type Prompt, type QuestionRequest } from './api'
import { Icon } from './icons'
import { Exact, exact } from './text'

/** A tap that was meant for something else must not answer. */
export const GUARD_MS = 500

export function heading(tool: string, subagent: boolean): string {
  if (tool === 'shell') return subagent ? 'Allow this shell command of a subagent?' : 'Allow this shell command?'
  return subagent ? `Allow ${exact(tool)} for a subagent?` : `Allow ${exact(tool)}?`
}

export function PromptSheet({ prompt, subagent, https }: { prompt: Prompt; subagent: boolean; https: boolean }) {
  const [ready, setReady] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [broad, setBroad] = useState(false)

  useEffect(() => {
    const timer = setTimeout(() => setReady(true), GUARD_MS)
    return () => clearTimeout(timer)
  }, [])

  async function answer(a: Answer) {
    if (!ready || busy) return
    setBusy(true)
    setError('')
    try {
      await answerPrompt(prompt.id, a) // the sheet goes away with the next state
    } catch (e) {
      const code = e instanceof ApiError ? e.code : ''
      if (code === 'broad_pattern') setBroad(true)
      if (code !== 'answered') setError((e as Error).message)
      setBusy(false)
    }
  }

  const r = prompt.request
  const off = !ready || busy
  return (
    <section class="prompt" aria-label="Waiting for your answer">
      <fieldset disabled={off}>
        {r.type === 'approval_request' ? (
          <Approval r={r} {...{ subagent, https, broad, answer }} />
        ) : (
          <Questions r={r} {...{ subagent, answer }} />
        )}
        <p class="error" role="alert">
          {error}
        </p>
      </fieldset>
    </section>
  )
}

/** Says when there is more to read: phones show no scroll bar. */
function Call({ children }: { children: preact.ComponentChildren }) {
  const box = useRef<HTMLDivElement>(null)
  const [more, setMore] = useState(false)
  const look = () => {
    const b = box.current!
    setMore(b.scrollHeight - b.scrollTop - b.clientHeight > 8)
  }
  useEffect(look)
  return (
    <>
      <div class="call" tabIndex={0} ref={box} onScroll={look}>
        {children}
      </div>
      {more && <p class="more">There is more. Scroll to read all of it.</p>}
    </>
  )
}

/** Every field of the call as it is, so nothing can hide behind a summary. */
function Input({ r }: { r: ApprovalRequest }) {
  if (r.input === null || typeof r.input !== 'object') {
    return (
      <pre>
        <Exact text={r.input == null ? r.summary : JSON.stringify(r.input)} />
      </pre>
    )
  }
  return (
    <dl>
      {Object.entries(r.input).map(([name, value]) => (
        <>
          <dt>
            <Exact text={name} />
          </dt>
          <dd>
            <pre>
              <Exact text={typeof value === 'string' ? value : JSON.stringify(value, null, 2)} />
            </pre>
          </dd>
        </>
      ))}
    </dl>
  )
}

interface ApprovalProps {
  r: ApprovalRequest
  subagent: boolean
  https: boolean
  broad: boolean
  answer(a: Answer): void
}

function Approval({ r, subagent, https, broad, answer }: ApprovalProps) {
  const [more, setMore] = useState<'' | 'always' | 'message'>('')
  const [pattern, setPattern] = useState(r.suggested_pattern)
  const [message, setMessage] = useState('')
  const [password, setPassword] = useState('')

  const noPassword = r.needs_sudo_password && !password
  const sudo = r.needs_sudo_password ? { sudoPassword: password } : {}
  // Only these two tools have rules with a pattern.
  const hasPattern = r.tool === 'shell' || r.tool === 'web_fetch'
  const rule = hasPattern && pattern !== r.suggested_pattern ? { pattern } : {}

  return (
    <>
      <h2>{heading(r.tool, subagent)}</h2>
      <Call>
        <Input r={r} />
        {r.dir && (
          <p>
            In <Exact text={r.dir} />
          </p>
        )}
        {r.auto_reason && (
          <p>
            The auto mode model flagged this:{' '}
            <q>
              <Exact text={r.auto_reason} />
            </q>
          </p>
        )}
        {r.auto_error && (
          <p>
            Auto mode could not check this: <Exact text={r.auto_error} />
          </p>
        )}
      </Call>

      {r.needs_sudo_password &&
        (https ? (
          <label>
            Your sudo password
            <input type="password" autocomplete="off" value={password} onInput={(e) => setPassword(e.currentTarget.value)} />
          </label>
        ) : (
          <p class="error">This needs your sudo password. GoMii takes it over HTTPS only.</p>
        ))}

      {more === 'always' && (
        <>
          {hasPattern ? (
            <label>
              {r.tool === 'shell' ? 'Always allow commands that match' : 'Always allow this host'}
              <input
                class="code"
                autocapitalize="off"
                autocorrect="off"
                spellcheck={false}
                value={pattern}
                onInput={(e) => setPattern(e.currentTarget.value)}
              />
            </label>
          ) : (
            <p>This allows every later call of this tool in the project.</p>
          )}
          <div class="row">
            <button type="button" class="soft" onClick={() => setMore('')}>
              Back
            </button>
            <button
              type="button"
              disabled={noPassword || (hasPattern && !pattern)}
              onClick={() => answer({ decision: 'allow_always', ...rule, ...sudo, ...(broad ? { allowBroad: true } : {}) })}
            >
              {broad ? 'Allow this broad rule' : 'Always allow'}
            </button>
          </div>
        </>
      )}
      {more === 'message' && (
        <>
          <label>
            Tell the agent what to do instead
            <textarea rows={3} value={message} onInput={(e) => setMessage(e.currentTarget.value)} />
          </label>
          <div class="row">
            <button type="button" class="soft" onClick={() => setMore('')}>
              Back
            </button>
            <button type="button" disabled={!message.trim()} onClick={() => answer({ decision: 'deny_steer', content: message })}>
              Deny and send
            </button>
          </div>
        </>
      )}
      {!more && (
        <div class="answers">
          <button type="button" class="allow" disabled={noPassword} onClick={() => answer({ decision: 'allow', ...sudo })}>
            <Icon name="check" />
            Allow
          </button>
          {r.can_allow_always && (
            <button type="button" class="always" onClick={() => setMore('always')}>
              <Icon name="shield" />
              Always allow
            </button>
          )}
          <button type="button" class="deny" onClick={() => answer({ decision: 'deny' })}>
            <Icon name="cross" />
            Deny
          </button>
          <button type="button" onClick={() => setMore('message')}>
            <Icon name="message" />
            Deny with a message
          </button>
          <button type="button" class="stop" onClick={() => answer({ decision: 'deny_stop' })}>
            <Icon name="stop" />
            Deny and stop
          </button>
        </div>
      )}
    </>
  )
}

function Questions({ r, subagent, answer }: { r: QuestionRequest; subagent: boolean; answer(a: Answer): void }) {
  const [at, setAt] = useState(0)
  const [answers, setAnswers] = useState(r.questions.map(() => ({ selected: [] as string[], text: '' })))
  const q = r.questions[at]
  const mine = answers[at]
  const put = (a: { selected: string[]; text: string }) => setAnswers(answers.with(at, a))
  const given = (n: number) => answers[n].selected.length > 0 || answers[n].text.trim() !== ''

  function pick(label: string) {
    if (!q.multiple) return put({ selected: [label], text: '' })
    const on = mine.selected.includes(label)
    // gohome wants the labels in the order of the question.
    const all = (q.options ?? []).map((o) => o.label)
    put({ ...mine, selected: all.filter((l) => (l === label ? !on : mine.selected.includes(l))) })
  }
  const last = at === r.questions.length - 1

  return (
    <>
      <h2>{subagent ? 'A subagent asks' : 'A question for you'}</h2>
      {r.questions.length > 1 && (
        <div class="tabs" role="tablist">
          {r.questions.map((x, n) => (
            <button type="button" role="tab" aria-selected={n === at} onClick={() => setAt(n)}>
              {given(n) && <Icon name="check" label="Answered" />}
              <Exact text={x.label || String(n + 1)} />
            </button>
          ))}
        </div>
      )}
      <Call>
        <p>
          <Exact text={q.question} />
        </p>
        {(q.options ?? []).map((o) => (
          <label class="option" key={at + o.label}>
            <input
              type={q.multiple ? 'checkbox' : 'radio'}
              name={'question-' + at}
              checked={mine.selected.includes(o.label)}
              onChange={() => pick(o.label)}
            />
            <span>
              <strong>
                <Exact text={o.label} />
              </strong>
              {o.description && (
                <small>
                  <Exact text={o.description} />
                </small>
              )}
            </span>
          </label>
        ))}
        <label>
          {q.options?.length ? 'Or in your own words' : 'Your answer'}
          <textarea
            rows={2}
            value={mine.text}
            onInput={(e) => {
              const text = e.currentTarget.value
              put({ selected: q.multiple || !text ? mine.selected : [], text })
            }}
          />
        </label>
      </Call>
      <div class="row">
        <button type="button" class="soft stop" onClick={() => answer({ decision: 'deny_stop' })}>
          Stop the run
        </button>
        {last ? (
          <button type="button" onClick={() => answer({ answers: answers.map((a) => ({ ...a, text: a.text.trim() })) })}>
            {answers.some((_, n) => given(n)) ? 'Answer' : 'Send without an answer'}
          </button>
        ) : (
          <button type="button" onClick={() => setAt(at + 1)}>
            Next
          </button>
        )}
      </div>
    </>
  )
}
