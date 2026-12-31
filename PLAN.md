# GoMii plan

GoMii is a small web server and phone-friendly web app that runs gohome sessions on your own network. It replaces the terminal, not the agent: gohome still does all agent work, and its TUI does not change.

**Needs:** gohome with control mode, protocol 1. The contract is in the gohome repo: `docs/superpowers/plans/2026-12-23-headless-control.md`, section "Protocol, version 1".

## Scope

| In version 1 | Not in version 1 |
|---|---|
| Browse sessions of the projects you allow | Editing gohome settings |
| Chat: send, steer, queue, stop | More than one run at a time |
| Approvals, sudo password, questions | Several users |
| Switch session, project, model and mode | Windows |
| Subagent views, images, compaction | Access from the internet |
| Install on the phone's Home Screen | Controlling a session that is open in the TUI |

Notifications come after version 1.

## Shape

```
phone / laptop browser
      |  HTTPS: GET and POST, plus one event stream (SSE)
GoMii server  ── one-shot: gohome --list-sessions, --show-session, --config, ...
      |
      |  stdin / stdout, JSON lines
gohome --control   (one process at a time, for the session you talk to)
```

| Part | Choice | Why |
|---|---|---|
| Server | Go, standard library | Same language as gohome, low memory, one file to install |
| Web app | TypeScript, Preact, Vite, built into the binary with `embed` | Small, and nothing else to host |
| Live updates | Server-sent events, with POST for input | Browsers reconnect by themselves and say what they saw last. No WebSocket library |
| Storage | Files in `~/.gomii` | Sessions stay in gohome. GoMii has no database |

## How GoMii uses gohome

| You do | GoMii does |
|---|---|
| Open the session list | `gohome --list-sessions`, filtered to the allowed projects |
| Open a session | `gohome --show-session <id> --cwd <dir>`. **No process is started**, so looking never blocks the TUI |
| Send a message | Starts `gohome --control --cwd <dir> --session <id> --model <its model>` if it is not running, waits for `ready`, sends `user_message` |
| Start a new session | The same without `--session` |
| Send during a run | `steer`. If one is already waiting, the message goes to GoMii's queue |
| Send in a subagent's view | `steer` with the subagent's `session_id` |
| Stop | `cancel` |
| Answer an approval or question | `approval_response`, `question_response` |
| Change mode | `set_mode` |
| Change model | Between runs: closes the process and starts it with the new `--model` |
| Switch session | Between runs: closes the process and starts one for the other session at the first message |
| Continue a parked session | Starts the process. gohome asks the parked call again |
| `/compact` | `compact` |
| Stop a run in the background | `gohome --stop-session <id> --cwd <dir>` |
| Delete a session | `gohome --delete-session <id> --cwd <dir>` |
| Pick from the model list | `gohome --config --cwd <dir>`. Only the model names go to the browser: `headers` in that output can hold secrets |

**Always pass `--model`.** gohome opens a session with `defaultModel` otherwise. If the old model is gone from the settings, ask the user to pick one.

## Process manager

It owns the only `--control` process.

| State | Meaning | Next |
|---|---|---|
| `none` | No process | `starting` |
| `starting` | Waiting for `ready` | `idle`, or `running` if the session was parked |
| `idle` | Waiting for a message | `running`, `closing` |
| `running` | A run is active | `waiting`, `idle` |
| `waiting` | An approval or question is open | `running`, `closing` (parks the call) |
| `closing` | stdin closed, waiting for the exit | `none` |

Rules:

- **Always read stdout**, in its own goroutine, whatever the browsers do. If GoMii stops reading, the agent stops.
- **One run at a time.** While a run is active, sending in another session is refused with three choices: wait, stop the run, or, at an approval, park it.
- **Queue.** Kept in GoMii's memory and editable. After `run_end` with `done`, the queued messages go out as one message, joined with newlines, as in the TUI. After any other outcome they wait for the user. A `steer_returned` or `rewound` text goes back to the input box.
- **Idle close.** After 10 minutes without a run the process is closed, so the TUI can open the session. The next message starts it again.
- **Yolo does not stick.** A new process starts in `ask` unless the user picks a mode again.
- **GoMii restarts.** gohome finishes the run by itself, or parks. GoMii then finds it with `--list-sessions` (`live`, `lockMode: background`), shows it read-only by reading `--show-session` every 2 seconds, and offers Stop. When it ends, the session opens as usual.
- **Start failures.** Show gohome's stderr text. Refuse a `protocol` other than 1 with a clear message.
- **Empty sessions.** gohome removes a session without messages when it exits. After a cancelled first message GoMii therefore keeps the process and does not change the model.
- **Long tool results** go to the browser without their middle part. The model still gets all of them.
- **Child environment.** Start gohome in its own session (`setsid`), without any `GOMII_*` variable. The agent's shell inherits that environment.

After each restart of a gohome process, the model has to read a file again before it can edit it. This is normal.

## Staying in sync with the phone

iOS stops web apps in the background, so a phone reconnects all the time. This has to be exact.

- GoMii numbers every line it gets from gohome, joins text deltas over 50 ms, and keeps the numbered events in memory.
- GoMii adds its own events: a user message was accepted, a prompt was answered, the queue changed, the process state changed. Other open browsers need them, and gohome does not send them.
- **Snapshot:** GoMii reads `--show-session` when a process starts and after each `run_end`, before it sends the next message. gohome promises that the file is complete then. The snapshot plus all later events is the exact state.
- **First load:** the browser gets the snapshot, the number of its last event, and the open prompt. Then it opens the event stream from that number.
- **Reconnect:** the browser sends `Last-Event-ID` and gets what it missed. If that is no longer in memory, it gets `reset` and loads the snapshot again.
- The web app reconnects as soon as it is visible again.
- Events after the newest snapshot are never dropped, whatever their size. Without them the snapshot would be useless.
- A POST carries an ID made by the browser. A repeat with the same ID does nothing, so a retry on bad Wi-Fi never sends a message twice.

After a compaction, a reload shows only the summary and what follows, as `/resume` does in the TUI.

## HTTP API

All paths need a login except `/api/login` and the static files.

| Method and path | Purpose |
|---|---|
| `POST /api/login`, `POST /api/logout` | |
| `GET /api/state` | Process state, active session, open prompt, queue |
| `GET /api/projects` | Allowed folders, each with its models |
| `GET /api/sessions` | Session list |
| `GET /api/sessions/{id}` | Snapshot and the number of its last event |
| `DELETE /api/sessions/{id}` | |
| `POST /api/sessions` | New session: project, model, mode, first message |
| `POST /api/sessions/{id}/messages` | Send, steer or queue. The answer says which one happened |
| `POST /api/sessions/{id}/open` | Continue a parked session |
| `POST /api/sessions/{id}/stop` | |
| `POST /api/sessions/{id}/park` | Put a session that waits for an answer aside |
| `POST /api/sessions/{id}/returned` | Take the text of a cancelled message for the input box. Only the first browser gets it |
| `POST /api/sessions/{id}/compact` | |
| `PATCH /api/sessions/{id}` | Change model or mode |
| `POST /api/prompts/{id}` | Answer an approval or question. 409 if it was already answered |
| `PUT /api/queue` | Edit or clear the queue. A message that was sent in the meantime does not come back |
| `GET /api/events` | Event stream |
| `POST /api/images` | Upload. Returns an ID to use in a message |
| `GET /api/sessions/{id}/images/{name}` | An image of the session |
| `GET /api/files?project=&q=` | File names for `@` |

Uploads are saved in `~/.gomii/uploads`. gohome has read the file when it answers `user_message` with `ok`, so GoMii can delete it then. Images are served only from the session's own `-images` folder.

## Security

GoMii gives shell access to your machine. Treat it that way.

- **Login:** one password, stored as an argon2id hash. Login attempts are slowed down. The cookie is `HttpOnly`, `Secure` and `SameSite=Strict`, and GoMii stores only a hash of its value.
- **Key:** browsers send the cookie to every HTTPS port of the host, so also to a server the agent started. Login therefore also returns a key. The web app keeps it in `localStorage`, which is separate for each port, and every request that is not a GET must carry it as `X-GoMii-Key`. A GET must never change anything.
- **Why hashes:** the agent's own shell can read GoMii's files and reach its port. It must not find anything there that lets it approve its own calls. In yolo mode this does not help: the agent can then do anything your user can.
- **Requests from other sites:** `http.CrossOriginProtection` from the standard library, plus a list of allowed host names.
- **Projects:** only folders in the config can be opened.
- **HTTPS:** without it GoMii refuses to take a sudo password. Plain HTTP is for development.
- **Sudo password:** goes straight to gohome. It is never logged, stored or put in an event.
- **Text from the model is untrusted.** Markdown becomes elements, never HTML text, so HTML from the model shows as text. Allow images only from GoMii itself (`Content-Security-Policy`). A remote image link could carry data out.
- **Approvals show exactly what will run.** Show control and text-direction characters as visible text, as the TUI does. The buttons do nothing for the first half second, so a tap meant for something else cannot approve a call.

### Getting HTTPS at home

| Way | Work | Notes |
|---|---|---|
| Tailscale certificate | Low if you already use it | A real certificate, so nothing to install on the phone |
| Your own CA, for example with `mkcert` | Install and trust it on each phone | Stays on the local network |
| Your own domain with a DNS challenge | Medium | A real certificate for a local address |

GoMii takes a certificate and key file, so all three work.

## Screens

1. **Sessions:** those that wait for you first, then grouped by project, newest first. An icon shows what runs and what is open in the TUI. A plus for a new session, and a gear for the theme and to log out.
2. **Chat:** your messages have a bar on the left. Thinking (closed) and each tool call are one line that opens. Subagents are a line that opens their own view. The dock at the bottom has the message box, and below it a picture, the approval mode, how full the context is, Stop and Send. The message box says if Send will send, steer or queue.
3. **Approval:** takes the place of the dock, with the full command, its folder and the classifier's reason. Buttons: Allow, Always allow (with the pattern to edit), Deny, Deny with a message, Deny and stop. A password field when sudo needs it.
4. **Question:** the same panel, with tabs for several questions, options to tap, and a text field.

**Themes:** Harbour, Graphite and Pine, all dark. A theme changes colours only (`web/src/theme.css`), and each device keeps its own.

**Desktop:** from 1000px wide the session list stays open next to the chat. Below that, GoMii looks as on a phone.

The design is in [docs/superpowers/specs/2026-12-25-ui-redesign-design.md](docs/superpowers/specs/2026-12-25-ui-redesign-design.md).

## Config: `~/.gomii/config.json`

```json
{
  "listen": "0.0.0.0:8443",
  "hosts": ["gomii.home.example"],
  "tlsCert": "/path/cert.pem",
  "tlsKey": "/path/key.pem",
  "gohome": "/usr/local/bin/gohome",
  "projects": ["/home/me/code/app"],
  "idleCloseMinutes": 10,
  "allowYolo": true
}
```

`gomii passwd` sets the password. `gomii` starts the server.

**Keep it running:**

- In a container, which is the usual way: Docker starts it again. A run ends with the container, see [the design](docs/superpowers/specs/2026-12-27-docker-design.md).
- Linux: a systemd user service with `KillMode=process`, so a restart of GoMii does not kill a run, and `loginctl enable-linger`.
- macOS: a launchd agent with `AbandonProcessGroup`.

## Repo layout

```
cmd/gomii/           main, passwd
internal/gohome/     protocol types, one-shot commands, the --control process
internal/runner/     process manager, queue, event numbers, snapshots
internal/api/        HTTP handlers, event stream, uploads
internal/auth/       password, cookie, host check
web/                 the web app
test/                real gohome with a fake model
```

`internal/gohome` is the only package that knows the protocol.

## Phases

Each phase ends with something you can use or check.

| # | Build | Done when |
|---|---|---|
| 0, done | Server, config, password, HTTPS, empty web app | You can log in from the phone over HTTPS |
| 1, done | `internal/gohome` and `internal/runner` | Tests with a real gohome and a fake model pass: all input lines, a killed GoMii, parked sessions, reconnect with no missing or double events |
| 2, done in an emulated phone | API and web app: sessions, chat, stop, steer, queue, approvals, questions | You finish a real task from the phone, including approvals, with the screen locked in between |
| 3, done | Model and mode, compaction, subagent views, images, `@` files, delete | Everything under "In version 1" works |
| 4, not tried on a phone | Home Screen install, icons, service files for Linux and macOS | It survives a reboot and a GoMii restart during a run |
| 5 | Notifications for "needs approval" and "run ended" | They arrive on a locked phone |

## Not checked yet

- iOS notifications with a certificate from your own CA. They need the Home Screen app, HTTPS, and internet access from the GoMii machine to Apple.
- How the web app behaves on a real iPhone when it comes back from the background. It was tried in WebKit with an iPhone profile only.
- Photos from an iPhone in HEIC format. gohome takes PNG, JPEG, GIF and WebP. The web app asks for these types and converts others if the browser can read them.
- A sudo call with a real password.
- `KillMode=process` with systemd, and a reboot. A restart by launchd with `AbandonProcessGroup` was tried: the run goes on.
