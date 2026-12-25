# GoMii UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give GoMii a dark, muted look with three themes, icon buttons, and a proper desktop layout.

**Architecture:** Colours move into one CSS file of variables, chosen by `data-theme` on `<html>`. Screens keep their data flow, and only markup and CSS change. Decisions that can be wrong (theme, times, order of sessions, words for Send, tool lines) become pure functions with tests. `App` shows one or two panes.

**Tech Stack:** Preact 11, TypeScript, Vite 8, plain CSS, Vitest. The Go server is not touched.

**Spec:** `docs/superpowers/specs/2026-12-25-ui-redesign-design.md`. Read it with this plan: it has the colour table, sizes, copy and behaviour, which are not repeated here. Mockups are in `.superpowers/brainstorm/2684-1798130061/content/` (`themes-desktop.html`, `login-bag.html`). Copy spacing and shapes from them. The spec wins where they differ.

## Global Constraints

- The only dependency change is `@fontsource/m-plus-rounded-1c` out, `@fontsource/hanken-grotesk` `^5.3.1` in.
- No change to Go code or to the Content-Security-Policy: no inline `<script>`, `<style>` or `style="..."` in `index.html`, no `data:` URLs.
- Themes change colours only. No colour value outside `theme.css`, `theme.ts`, `index.html`, the manifest and the app icon.
- `--wait` only for: waits for the user, the bag's tie, `mark` on hidden characters.
- Inputs are at least 16px. Tap areas are at least 44 by 44px, except tool and thinking lines at 36px high.
- Font weights 400, 500, 600. Corners 8, 10, 12, 16px. Spacing in steps of 4px.
- Icon-only buttons have `aria-label` and `title`. SVGs are `aria-hidden`.
- Unchanged: `GUARD_MS` 500, `Exact`/`exact` on all model and tool text, all fields of a call shown, "There is more" hint, HTTPS rule for the sudo password, broad rule confirmation, drafts, `--height`, safe areas, Enter only with `(pointer: fine)`.
- Never stop, replace or reconfigure the GoMii that runs from `~/.local/bin/gomii`, and never use the real `~/.gomii` or `~/.gohome` for tests.
- Commit messages end with `Generated with AI`.

## Review Focus

1. A tool with a name like `constructor`, or with hidden characters: general icon, visible name, no crash. (Task 4)
2. Login on a 375 by 667 phone with the keyboard open: password field and Log in stay visible. (Task 7)
3. `localStorage` throws or holds an unknown theme: Harbour, and the app starts. (Task 1)
4. Very long words: a path, a session title, a model name in a chip. Nothing scrolls sideways at 375px. (Tasks 3, 4, 5)
5. The phone's clock is behind the server: a time in the future shows `now`. (Task 3)

## Files

| File in `web/src` | Responsibility |
|---|---|
| `theme.css` (new) | variables of the three themes |
| `theme.ts` (new) | read, set and keep the theme |
| `icons.tsx` (new) | `Icon`, `IconButton`, `Ring` |
| `sheet.tsx` (new) | the dialog with a title and a close icon |
| `settings.tsx` (new) | app settings: theme and Log out |
| `tools.ts` (new) | icon, line and state of a tool call |
| `items.tsx` (new) | messages, tool calls, thinking and pending messages, moved out of `chat.tsx` |
| `style.css` | everything else; rewritten part by part |
| `app.tsx`, `sessions.tsx`, `chat.tsx`, `composer.tsx`, `prompt.tsx`, `new.tsx`, `parts.tsx`, `conflict.tsx`, `login.tsx`, `main.tsx` | changed in place |

## Browser check

Used at the end of every task. `S` is a scratch folder outside the repo.

- Set up once: `$S/home/.gomii/config.json` with `listen` `127.0.0.1:8555`, `hosts` `["localhost"]`, no certificate, the full path of gohome (`$HOME/projects/GoHome/bin/gohome`) and two scratch git repos as `projects`. Copy the user's `~/.gohome/settings.json` to `$S/home/.gohome/` with mode 600, so runs use a real model. Set a password with `HOME=$S/home $S/gomii passwd`.
- Build and start: `make web && go build -o $S/gomii ./cmd/gomii`, then `HOME=$S/home $S/gomii` in the background.
- Look: `playwright-cli open --browser webkit http://localhost:8555`, `resize 375 812`, `screenshot`. Install WebKit once with `playwright-cli install-browser webkit`.
- **Width check:** `playwright-cli eval "() => document.documentElement.scrollWidth <= innerWidth"` gives `true`.
- **Tap check:** `playwright-cli eval "() => [...document.querySelectorAll('button,a,select,summary')].filter(e => e.offsetParent && e.getBoundingClientRect().height < 44).map(e => e.outerHTML.slice(0, 80))"`. Only tool and thinking lines, links in text, and controls whose tap area is made larger with `::after` may be listed.

---

### Task 1: Themes and font

**Files:**
- Create: `web/src/theme.css`, `web/src/theme.ts`
- Modify: `web/src/main.tsx`, `web/src/style.css`, `web/index.html`, `web/public/manifest.webmanifest`, `web/package.json`
- Test: `web/src/theme.test.ts`

**Interfaces:**
- Produces: `type Theme = 'harbour' | 'graphite' | 'pine'`, `THEMES: { id: Theme; name: string; bg: string }[]`, `readTheme(): Theme`, `setTheme(t: Theme): void` (sets `data-theme`, both the meta tag and `localStorage`), `applyTheme(t: Theme): void` (the same without storing)
- Produces: CSS variables `--bg --card --up --line --ring --edge --text --strong --soft --acc --wait --stop`

- [ ] **Step 1: Write the failing tests** in `theme.test.ts`, with `vi.stubGlobal('localStorage', ...)` as in `change.test.ts`

```ts
test('the stored theme', () => {
  stored('pine'); expect(readTheme()).toBe('pine')
  for (const bad of [null, '', 'light', 'constructor']) { stored(bad); expect(readTheme()).toBe('harbour') }
})
test('storage that cannot be read', () => {
  vi.stubGlobal('localStorage', { getItem: () => { throw new Error('denied') } })
  expect(readTheme()).toBe('harbour')
})
test('theme.css and theme.ts have the same themes and backgrounds', () => {
  // css is theme.css, imported with ?raw
  for (const t of THEMES) expect(css).toMatch(new RegExp(`data-theme=['"]?${t.id}['"]?\\][^}]*--bg: ${t.bg};`))
})
```

- [ ] **Step 2: Run** `cd web && npx vitest run src/theme.test.ts`. Expected: FAIL, no module `./theme`.
- [ ] **Step 3: Write `theme.ts` and `theme.css`.** The storage key is `gomii-theme`. A failing `setItem` is ignored: the theme still changes. Harbour's variables are on `:root, [data-theme='harbour']`, so there are colours before any script runs. `color-scheme: dark` on `:root`.
- [ ] **Step 4: Use them.** `main.tsx` imports `theme.css` before `style.css`, imports Hanken Grotesk `latin-400/500/600.css`, and calls `applyTheme(readTheme())` before `render`. `index.html` has one `theme-color` meta, `#19212b`. The manifest's two colours are `#19212b`.
- [ ] **Step 5: Rename in `style.css`:** `--ground` to `--bg`, `--plastic` to `--card`, `--print` to `--text`, `--print-soft` to `--soft`, `--action` to `--acc`, `--on-action` to `--bg`, `--tie` to `--wait`. Text on `--wait` is `--bg`. Weights 700 and 800 become 600. Delete the old `:root` colours. `grep -nE '#[0-9a-f]{6}|light-dark|--(ground|plastic|print|action|tie)' src/style.css` gives nothing.
- [ ] **Step 6: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 7: Browser check.** The app is dark and works. With `data-theme` set by hand to each theme, colours change on every screen.
- [ ] **Step 8: Commit** `feat(web): three dark themes and a new font`

### Task 2: Icons, sheets and app settings

**Files:**
- Create: `web/src/icons.tsx`, `web/src/sheet.tsx`, `web/src/settings.tsx`
- Modify: `web/src/chat.tsx` (its `Settings` dialog goes to `sheet.tsx`), `web/src/sessions.tsx` (header only), `web/src/style.css`

**Interfaces:**
- Consumes: `THEMES`, `readTheme`, `setTheme`
- Produces: `type IconName = 'back' | 'plus' | 'gear' | 'tune' | 'close' | 'image' | 'send' | 'stop' | 'check' | 'cross' | 'dash' | 'dot' | 'clock' | 'spinner' | 'terminal' | 'file' | 'pencil' | 'globe' | 'search' | 'person' | 'question' | 'book' | 'wrench' | 'thought' | 'shield' | 'message' | 'chevron' | 'logout' | 'compress' | 'trash' | 'offline'`
- Produces: `Icon({ name, label? }: { name: IconName; label?: string })` (with a label it is `role="img"`, without one `aria-hidden`), `IconButton({ icon, label, ...button props })` (`type="button"`, sets `aria-label` and `title`), `Ring({ full }: { full: number })` (0 to 100, larger values are shown as 100)
- Produces: `Sheet({ title, close, children }: { title: string; close(): void; children })`, `AppSettings({ close, loggedOut }: { close(): void; loggedOut(): void })`

- [ ] **Step 1: Write `icons.tsx`** with paths from Lucide on a 24 by 24 grid, stroke 1.7, `currentColor`, and the ISC notice in a comment at the top. `spinner` turns with the existing `turn` animation and stops with reduced motion.
- [ ] **Step 2: Write `sheet.tsx`** from the dialog in `chat.tsx`: `showModal`, closes on Escape and on a tap outside, title 17px, close icon. Bottom sheet below 40rem, centred above. Use it for the session settings. Compact and Delete get their icons, and the old Close button goes.
- [ ] **Step 3: Write `settings.tsx`:** "Theme on this device", three buttons with `aria-pressed` that call `setTheme` at once, each with a sample inside an element with its own `data-theme`. Then Log out with its icon, using `logout()`. A failure shows its message in the sheet.
- [ ] **Step 4: In `sessions.tsx`** the gear replaces the Log out button and opens `AppSettings`.
- [ ] **Step 5: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 6: Browser check.** Pick Pine, reload: still Pine. Escape, the close icon and a tap outside all close the sheet, and focus goes back to the gear.
- [ ] **Step 7: Commit** `feat(web): icons, sheets and a theme picker`

### Task 3: Session list

**Files:**
- Modify: `web/src/sessions.tsx`, `web/src/style.css`
- Test: `web/src/text.test.ts` (the `marks and times` test), `web/src/sessions.test.ts` (new)

**Interfaces:**
- Consumes: `Icon`, `IconButton`
- Produces: `short(then: Date, now?: Date): string` (replaces `ago`), `mark(s, app): { icon: IconName; text: string; waits?: boolean } | undefined`, `arrange(projects: Project[], groups: Group[], app: State): { waits: { s: Listed; project: string }[]; rest: { project: Project; showPath: boolean; total: number; loaded: number; sessions: Listed[] }[] }`

- [ ] **Step 1: Write the failing tests**

```ts
test('short times', () => {
  const now = new Date(2026, 11, 24, 12, 0)
  const at = (minutes: number) => short(new Date(now.getTime() - minutes * 60_000), now)
  expect([-5, 0.5, 1, 59, 60, 23 * 60, 24 * 60, 6 * 1440].map(at)).toEqual(['now', 'now', '1 min', '59 min', '1 h', '23 h', '1 d', '6 d'])
  expect(at(7 * 1440)).toBe('Dec 17')
  expect(at(365 * 1440)).toBe('Dec 24, 2025')
})
test('sessions that wait come first and leave their project', () => {
  // project a: s1 parked, s2; project b: s3, which is app.session with process 'waiting'
  const { waits, rest } = arrange(projects, groups, app)
  expect(waits.map((w) => [w.s.id, w.project])).toEqual([['s1', 'a'], ['s3', 'b']])
  expect(rest.map((r) => r.sessions.map((s) => s.id))).toEqual([['s2'], []])
  expect(rest[0]).toMatchObject({ total: 2, loaded: 2 })
})
test('projects with the same name show their path', () => { /* two named 'app', one 'web': showPath is [true, true, false] */ })
```

  In `marks and times`, replace the two `ago` lines, and expect icon `clock` for parked, `terminal` for foreground, `spinner` for background and for `process: 'running'`.

- [ ] **Step 2: Run** `npx vitest run`. Expected: FAIL, `short` and `arrange` are not exported.
- [ ] **Step 3: Implement the three functions.** `short` rounds down. The year shows only when it is another year.
- [ ] **Step 4: Rebuild the list** as in the spec, Sessions. The time is a `<time>` with the full local date as `title`. A row without a mark has the faint `dot`. "No sessions yet" depends on `total === 0`, and "Show more" on `loaded < total`, so waiting sessions do not cause either.
- [ ] **Step 5: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 6: Browser check** with a parked, a running and a terminal session, and a session whose first message is one 200-letter word. Width check and tap check.
- [ ] **Step 7: Commit** `feat(web): a compact session list with waiting sessions first`

### Task 4: Messages and tool calls

**Files:**
- Create: `web/src/tools.ts`, `web/src/items.tsx`
- Modify: `web/src/chat.tsx` (moves out `ItemView`, `Pictures`, `fields`, `ToolView`, `Pending`), `web/src/style.css`
- Test: `web/src/tools.test.ts`

**Interfaces:**
- Consumes: `Icon`, `Tool` from `transcript.ts`
- Produces: `toolState(tool: Tool, live: boolean): 'failed' | 'done' | 'did not run' | 'running' | 'next'`, `toolLine(tool: Tool): { icon: IconName; name?: string; line: string }` (`name` only for tools GoMii does not know), `fields(input: string)` as today
- Produces from `items.tsx`: `ItemView`, `Pending`, with today's props

- [ ] **Step 1: Write the failing tests**

```ts
const tool = (name: string, input: unknown) => ({ kind: 'tool', id: '1', name, input: JSON.stringify(input), images: [] }) as Tool
test('lines of tool calls', () => {
  expect(toolLine(tool('shell', { command: 'npm test' }))).toEqual({ icon: 'terminal', line: 'npm test' })
  const icons = { read: 'file', write: 'file', edit: 'pencil', web_fetch: 'globe', web_search: 'search', subagent: 'person', question: 'question', skill: 'book' }
  for (const [name, icon] of Object.entries(icons)) expect(toolLine(tool(name, {})).icon).toBe(icon)
  expect(toolLine(tool('question', { questions: [{ question: 'Which?' }] })).line).toBe('Which?')
})
test('tools that GoMii does not know', () => {
  for (const name of ['deploy', 'constructor', '__proto__']) expect(toolLine(tool(name, { path: 'x' }))).toEqual({ icon: 'wrench', name, line: 'x' })
  expect(toolLine(tool('sh\u202eell', {})).name).toBe('sh\\u202eell')
})
test('input that is not JSON', () => expect(toolLine({ ...tool('shell', ''), input: '{"comm' }).line).toBe('{"comm'))
test('states of tool calls', () => { /* result+failed: failed; result: done; no result, not live: did not run; started: running; else next */ })
```

- [ ] **Step 2: Run** `npx vitest run src/tools.test.ts`. Expected: FAIL, no module `./tools`.
- [ ] **Step 3: Implement `tools.ts`** with today's logic from `ToolView`. Icons are in a `Map`. `name` and `line` go through `exact`, and `line` is cut to 200 characters as today.
- [ ] **Step 4: Move the components to `items.tsx` and restyle them** as in the spec, Chat. State icons: `check`, `cross`, `spinner`, `dash`, and none for `next`; each has its state as a label. An opened call starts with the tool's name. Queued messages keep Edit, Save and Remove.
- [ ] **Step 5: Restyle Markdown:** headings 17px for `aria-level` 3 and 4, 16px for the rest. Tables and code scroll or wrap inside their own box.
- [ ] **Step 6: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 7: Browser check** with a finished, a failed and a running call, thinking, a subagent, a picture, a table and a 300-character path. The timeline stays at the end while text streams in. Width check.
- [ ] **Step 8: Commit** `feat(web): quieter messages and one-line tool calls`

### Task 5: Dock, chips and new session

**Files:**
- Modify: `web/src/composer.tsx`, `web/src/chat.tsx`, `web/src/new.tsx`, `web/src/parts.tsx`, `web/src/conflict.tsx`, `web/src/style.css`
- Test: `web/src/composer.test.ts`

**Interfaces:**
- Consumes: `Icon`, `IconButton`, `Ring`, `Sheet`
- Produces: `sendWords(p: { running: boolean; child: boolean; steer: boolean; queued: boolean }): { label: string; placeholder: string }` in `composer.tsx`
- `Composer` keeps its props. `children` is now what sits between the add picture icon and send: chips first, then stop.

- [ ] **Step 1: Write the failing test**

```ts
test('what Send does', () => {
  const p = { running: false, child: false, steer: false, queued: false }
  expect(sendWords(p)).toEqual({ label: 'Send', placeholder: 'Message' })
  expect(sendWords({ ...p, queued: true })).toEqual({ label: 'Send all', placeholder: 'Message, or send the queue' })
  expect(sendWords({ ...p, running: true })).toEqual({ label: 'Steer', placeholder: 'Steer the run' })
  expect(sendWords({ ...p, running: true, steer: true })).toEqual({ label: 'Queue', placeholder: 'Queue for after this run' })
  expect(sendWords({ ...p, running: true, child: true })).toEqual({ label: 'Steer', placeholder: 'Message for the subagent' })
})
```

- [ ] **Step 2: Run** `npx vitest run src/composer.test.ts`. Expected: FAIL, `sendWords` is not exported.
- [ ] **Step 3: Implement `sendWords`** and use it in `chat.tsx` with today's conditions.
- [ ] **Step 4: Build the dock** as in the spec: a borderless text box, then one row with add picture, chips, stop and send. Chips are the model (from 1000px only), the mode (Yolo in `--stop`) and `Ring` with the per cent. They open the session settings. A chip cuts off long text at 12rem. The `.status` line goes. The header's `tune` icon opens the same sheet, also during an approval, and is absent in a subagent's view.
- [ ] **Step 5: Restyle what sits around it:** the `@` and `/` names above the box, the pictures to send, notices, the parked call in `--wait`, the conflict panel, "Not connected" on `--card` with the `offline` icon, and the bar for another session that waits.
- [ ] **Step 6: Restyle the new session screen:** back icon, title, project name and full path, model, approval rows, then the dock with the label Start and "What should the agent do?".
- [ ] **Step 7: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 8: Browser check:** send, steer, queue, stop, add and remove a picture, `@` and `/`, a draft after a reload, a conflict between two sessions, and offline with `network-state-set offline`. A model with a 60-letter name at 1000px. Width and tap checks.
- [ ] **Step 9: Commit** `feat(web): one dock for the message box and session controls`

### Task 6: Approvals and questions

**Files:**
- Modify: `web/src/prompt.tsx`, `web/src/style.css`
- Test: `web/src/prompt.test.ts`

**Interfaces:**
- Produces: `heading(tool: string, subagent: boolean): string`

- [ ] **Step 1: Write the failing test**

```ts
test('titles of approvals', () => {
  expect(heading('shell', false)).toBe('Allow this shell command?')
  expect(heading('shell', true)).toBe('Allow this shell command of a subagent?')
  expect(heading('web_fetch', false)).toBe('Allow web_fetch?')
  expect(heading('web_fetch', true)).toBe('Allow web_fetch for a subagent?')
  expect(heading('sh\u200bell', false)).toBe('Allow sh\\u200bell?')
})
test('the guard time', () => expect(GUARD_MS).toBe(500))
```

- [ ] **Step 2: Run** `npx vitest run src/prompt.test.ts`. Expected: FAIL, `heading` is not exported.
- [ ] **Step 3: Implement `heading`** and restyle the panel as in the spec, Approval. One set of five buttons in the order Allow, Always allow, Deny, Deny with a message, Deny and stop. CSS alone makes the list below 1000px and the wrapping row above, where `order` puts Deny second. Do not change `PromptSheet`, `Call`, `Input`, or what each button sends.
- [ ] **Step 4: Restyle questions** as in the spec. An answered chip has the `check` icon instead of the underline.
- [ ] **Step 5: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 6: Browser check** at 375 by 667 and 1000 wide: allow, deny, always allow with an edited pattern, deny with a message, a 60-line command that shows "There is more", and a question with two parts. A tap within 500 ms does nothing. Every field of the call has its name.
- [ ] **Step 7: Commit** `feat(web): clearer approvals and questions`

### Task 7: Login

**Files:**
- Modify: `web/src/login.tsx`, `web/src/app.tsx`, `web/src/parts.tsx`, `web/src/style.css`

**Interfaces:**
- Changes: `loggedOut(): void` now means "show the login". `App` keeps `login: boolean`, shows only `<Login done={...}>` while it is true, and `done` loads all screens again. `Failed` calls `loggedOut` in an effect for status 401 and draws nothing.

- [ ] **Step 1: Move the login into `App`** as above, so two panes can never show two forms.
- [ ] **Step 2: Rebuild `login.tsx`** with the bag SVG from `login-bag.html`, `aria-hidden`, behind the form. Keep the hidden user name field, `autocomplete`, and the error with `role="alert"`. The subtitle is "Your gohome sessions".
- [ ] **Step 3: Lay it out for the keyboard.** The screen is `var(--height, 100dvh)` high and hides what sticks out. The form is placed in that height, and the bag is placed relative to the form, so both move up together.
- [ ] **Step 4: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 5: Browser check.** At 375 by 667, set `--height` to `330px` on `<html>` to stand in for the keyboard: field and Log in are inside the first 330px. A wrong password shows its error. After login the address from before opens. Delete the cookie and reload: the form shows once.
- [ ] **Step 6: Commit** `feat(web): login with the bag in the background`

### Task 8: Desktop

**Files:**
- Modify: `web/src/app.tsx`, `web/src/sessions.tsx`, `web/src/chat.tsx`, `web/src/new.tsx`, `web/src/style.css`

**Interfaces:**
- Produces: `useWide(): boolean` in `app.tsx`, from `matchMedia('(min-width: 1000px)')` and its `change` event
- `Sessions` gets `wide: boolean` and `open?: string`, the ID of the open session

- [ ] **Step 1: Two panes in `App`:** `Sessions` when wide or when the route is `sessions`, and the screen of the route when it is not `sessions`. With a wide window and no session, "Pick a session, or start a new one." Keep the element order and keys the same in both cases, so a resize does not remount an open chat and its pictures stay.
- [ ] **Step 2: Style it:** the list is 300px wide and scrolls alone. The timeline, dock and approval are centred at 760px at most. The open row has `aria-current="page"` and `--up`. In the wide layout the list is a `<nav aria-label="Sessions">`, so the page has one `<main>`.
- [ ] **Step 3: Hide when wide:** the back button of a chat and of a new session (not in a subagent's view), and the bar for another session that waits.
- [ ] **Step 4: Hover, pressed and focus styles** from the theme's colours. Hover only inside `@media (hover: hover)`.
- [ ] **Step 5: Run** `npx tsc && npm test`. Expected: all pass.
- [ ] **Step 6: Browser check** in Chromium at 1000 and 1440 wide: open several sessions and see the list keep its scroll position. Resize from 1200 to 800 and back with a picture waiting to be sent: it stays. Go through list, chat, approval and settings by keyboard only. At 932 by 430 (iPhone landscape) the phone layout shows. At 375, `playwright-cli requests` shows one event stream.
- [ ] **Step 7: Commit** `feat(web): session list beside the chat on desktop`

### Task 9: Whole check and docs

**Files:**
- Modify: `PLAN.md` (Screens), `README.md` (first lines and Use, where they describe the UI)

- [ ] **Step 1: Clean up.** Remove CSS classes that no component uses. `grep -rn "m-plus\|rounded-1c" web/src web/package.json` gives nothing.
- [ ] **Step 2: Run** `make test GOHOME=$HOME/projects/GoHome/bin/gohome`. Expected: Go and web tests pass, and no test is skipped for a missing gohome.
- [ ] **Step 3: One real run** in WebKit with the iPhone 15 profile, and one in Chromium at 1440: new session, steer, queued message, approval, question, subagent, settings, log out.
- [ ] **Step 4: Screenshots** of every screen in the three themes at 375, 430, 932 by 430, 1000 and 1440 wide. Look at each one against the spec and the mockups, and fix what differs.
- [ ] **Step 5: Accessibility:** contrast of all text on `--bg`, `--card` and `--up` is at least 4.5:1, of `--edge` at least 3:1. No animation with reduced motion.
- [ ] **Step 6: Update the docs.** Describe the new screens, themes and desktop layout in PLAN.md.
- [ ] **Step 7: Commit** `docs: the new UI`, stop the test GoMii, delete `$S/home` (it holds a copy of the model settings).
- [ ] **Step 8: Hand over.** The user installs the build and tries it on their own iPhone. Until then, say that it was not tried on a real phone.
