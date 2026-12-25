# GoMii UI redesign

Date: 2026-12-25. Status: waiting for approval.

**(call)** marks a choice made while writing this, not one the user asked for.

## Why

The current look is childish and not polished: a rounded font in heavy weights, very round corners, thick yellow bands, and buttons that all have the same size and weight.

GoMii is mostly used on an iPhone to see which session needs an answer, answer it, and read what the agent did. The new look should make that quick and be easy on the eyes. It should also look decent on a desktop.

## Goals

- Dark, muted colours that are easy to read.
- Three themes to pick from: Harbour, Graphite and Pine.
- Icons instead of words on buttons where the meaning stays clear.
- iPhone first. A proper layout on desktop, not a stretched phone screen.
- More of the conversation on the screen.

## Not goals

- No light theme. The current light look goes away.
- No new features, apart from the theme picker.
- No change to the Go server or the API.
- No change to the app icon.

## What would make this a failure

- Something that works today is lost or harder to reach.
- A tap runs a command because a button was not clear.
- Muted turns into hard to read.
- A safety behaviour changes. These stay exactly as they are:
  - the 500 ms guard before an approval can be answered
  - every field of a call shown in full, with hidden characters made visible
  - the "There is more" hint
  - the sudo password only over HTTPS
  - the second confirmation for a broad rule

## Mockups

Local only, not in git, in `.superpowers/brainstorm/2684-1798130061/content/`:

- `themes-desktop.html`: sessions, chat, approval, settings and desktop, in all themes
- `login-bag.html`: login, with the bag drawing to use

They show the approved look. Where this document differs from them, this document wins.

## Themes

A theme changes colours only. Layout, font and sizes are the same in all three.

| Variable | Use | Harbour | Graphite | Pine |
|---|---|---|---|---|
| `--bg` | page | `#19212b` | `#201f1e` | `#1b211e` |
| `--card` | panels, sheets, input dock | `#222c38` | `#2b2a28` | `#242b27` |
| `--up` | chips, selected row, second button | `#2c3847` | `#383633` | `#303934` |
| `--line` | dividers | `#2b3643` | `#383633` | `#2f3833` |
| `--ring` | empty part of the context ring | `#4a5a6d` | `#57534e` | `#505d55` |
| `--edge` | borders of input fields | `#627790` | `#78736c` | `#66776d` |
| `--text` | text | `#d3dae2` | `#dedad4` | `#dbdacc` |
| `--strong` | the user's messages | `#eaf0f6` | `#f2eee8` | `#efeee2` |
| `--soft` | secondary text, quiet icons | `#95a3b3` | `#a8a39c` | `#9da69b` |
| `--acc` | main button, running, links, focus | `#93b1cf` | `#d4cec4` | `#aac0a0` |
| `--wait` | waits for you | `#d5b377` | `#d8b36c` | `#d6b070` |
| `--stop` | stop, delete, errors, failed | `#dc9a9a` | `#dd9a8a` | `#d99a88` |

- Text on an `--acc` button is `--bg`.
- `--wait` is only for things that wait for the user, the tie of the bag, and the marks on hidden characters.
- Text has a contrast of at least 4.5:1 on `--bg`, `--card` and `--up`. Field borders have at least 3:1. The values above meet this. `--edge` is new since the mockups for that reason. **(call)**
- State is never shown by colour alone. The icon or its shape changes too.

**Picking a theme**

- A gear on the session list opens Settings, with three theme buttons and Log out. Each button shows a small sample of its theme.
- A tap changes the theme at once.
- The choice is kept in `localStorage` on that device. Harbour is the default, also when the stored value is unknown or storage cannot be read.
- The theme is set before the first screen is drawn, also on login. The Content-Security-Policy allows no inline scripts, so this must be a file.
- The `theme-color` meta tag follows the theme. The manifest uses Harbour's `--bg`.
- `color-scheme` is `dark`, so native pickers are dark too.

## Type, sizes and icons

- **Font:** Hanken Grotesk in weights 400, 500 and 600, served by GoMii itself through `@fontsource`. It replaces M PLUS Rounded 1c. Code uses the system's monospace font.
- **Text sizes:** 16px for text and all input fields (iOS zooms in below that), 13px for times and details, 13px for code, 14px for project names and field labels, 17px for panel titles, 20px for page titles, 30px for the name on login. Use `rem`.
- **Headings in messages:** 17px for levels 1 and 2, 16px for the rest, all weight 600. **(call)**
- **Corners:** 8px for chips, 10px for buttons and fields, 12px for panels, 16px for the top of sheets. **(call)**
- **Touch:** every control has a tap area of at least 44 by 44px, also when it looks smaller. The one exception is a line for a tool call or thinking: full width, but 36px high, so a long run stays compact. **(call)**
- **Icons:** one set of line icons, 20px, 17px inside rows, as SVG in the app. Take the shapes from Lucide (ISC licence, keep its notice) and add no icon library. **(call)**
- Every button with only an icon has an `aria-label`, and a `title` for the mouse.

**Icon only:** back, new session, settings (app and session), add a picture, send, stop the run, close.

**Icon and word:** everything in an approval, Log out, Compact, Delete, Stop the run in a notice.

**Words only:** Log in, Continue, Next, Answer, Show more, Show earlier messages, the choices when another session is busy, and Edit, Save and Remove on a queued message.

## Screens

### Sessions

- Header: "Sessions" and the gear.
- Sessions that wait for the user move to the top, out of their project. Each is a taller tinted row with a clock icon, the title, and "Waits for you in <project>". There can be several.
- Then each project: its name, a plus for a new session, and one row per session, 44px high. The folder path moves to the new session screen and is the `title` of the project name. Two projects with the same name both show their path. **(call)**
- A row has a state icon, the title on one line, and a short time: `now`, `5 min`, `3 h`, `2 d`, and after a week the date.
- State icons: a spinner for running (also in the background), a terminal for open in a terminal, and a small faint dot for everything else. The mockup has a check mark there, but GoMii does not know if a session ended well. **(call)** Each icon has its words as a label.
- Project errors, "No sessions yet", "No projects yet" and "Show more of N" stay.

### Chat

- Header: back, the title on one line, and an icon for session settings.
- **The user's messages** have a bar in `--acc` on the left, in `--strong` and weight 500. No bubble.
- **Messages not read yet** (steer and queue) have the same bar, dashed, with their note and buttons.
- **The agent's text** sits on the page with no box. Code blocks sit on `--card`.
- **A tool call** is one line: an icon for the kind of tool, its command or path in monospace, and its state at the right. States are a check, a cross in `--stop`, a spinner, a dash for "did not run", and nothing for "next". A tap opens the full input and result, with the tool's name.
- Icons by tool: terminal for `shell`, globe for `web_fetch`, a person for `subagent`. The builder picks icons for gohome's other tools. A tool GoMii does not know gets a general icon and its name in the line. **(call)**
- **Thinking** is a line like a tool call and starts closed.
- **The dock** at the bottom is one panel: the text box, and below it one row with add picture, a chip for the mode, a chip with a ring for how full the context is, stop (only during a run) and send. Desktop adds a chip for the model. The separate status line goes away. The chips open session settings. Yolo is shown in `--stop`.
- Send is one icon for all cases, so the text box says what it does: "Message", "Steer the run", "Queue for after this run", "Message, or send the queue", and "Message for the subagent". The `aria-label` keeps the words Send, Send all, Steer and Queue. **(call)**
- The names for `@` and `/` open above the text box, on `--card`.
- **A subagent's view** has the title "Subagent", a back button to the main chat, and no chips or settings, as today.
- Notices (run in the background, open in a terminal, a parked call) take the place of the dock or sit above it, as today. The parked call uses `--wait`.
- "Not connected" is a quiet bar with an icon, no longer yellow, because yellow means "waits for you". **(call)**

### Approval

- It takes the place of the dock and has a 2px line in `--wait` on top.
- The title is "Allow this shell command?" for `shell` and "Allow <tool>?" for others. For a subagent it says so.
- The call sits on `--bg` with its field names, folder, and the auto mode reason, as today.
- **iPhone:** a list of full-width buttons, 46px each: Allow, Always allow, Deny, Deny with a message, Deny and stop. Allow is in `--acc`, Deny and stop in `--stop`.
- **Desktop:** the same buttons in one row. Allow is filled with `--acc`, Deny with `--up`, and Deny and stop is at the far right. The row wraps when it does not fit.
- Always allow and Deny with a message replace the buttons with their field, Back, and the final button, as today.
- The password field sits above the buttons. The panel scrolls when it does not fit, for example with the keyboard open.

### Question

- The same panel as an approval, with the title "A question for you" or "A subagent asks".
- Several questions show as chips in a row that scrolls. An answered one has a check mark.
- Each option is a full-width row with its radio button or checkbox, label and description. Then the field for own words.
- At the bottom: Stop the run, and Next or Answer.

### New session

- Back, the title "New session", the project's name and full path.
- Model, then approvals as option rows like in a question, then the dock with add picture and send. Its text box says "What should the agent do?".

### Session settings and app settings

- Sheets from the bottom on iPhone, centred on desktop, with a title and a close icon.
- Session settings: model, approvals, the note about the reset to Ask, Compact, and Delete in `--stop`. Delete still asks first.
- App settings: theme and Log out. A failed log out shows its error there.

### Login

- The bag is a large quiet shape behind the form, in `--card` on `--bg`, with fold lines in `--up` and the tie in `--wait`. It runs off the bottom of the screen. It is decoration, so screen readers skip it.
- The form on top: "GoMii", "Your gohome sessions", the password, its error, and Log in.
- With the iPhone keyboard open, the password field and Log in must be visible. The bag moves up with the form and can be cut off at the top.

## Desktop

- From 1000px wide, the session list stays open on the left, 300px wide, and the rest shows the chat or the new session form. Below that, GoMii uses the phone layout. The limit keeps an iPhone in landscape on the phone layout. **(call)**
- The chat column is at most 760px wide and centred.
- The open session is marked in the list. The list keeps its scroll position when another session opens.
- With no session open, the right side says "Pick a session, or start a new one."
- The phone layout loads only the screen it shows, so a phone does not keep a second event stream open.
- The chat's back button and the "Another session waits for you" bar are hidden, because the list shows both. The back button stays in a subagent's view. **(call)**
- Login fills the whole window. When the login has expired, it shows once, not in both parts.
- Rows, buttons and links react to the mouse, and everything works by keyboard with a visible focus ring.

## Constraints

- Preact, plain CSS and Vite stay. The only dependency change is the font.
- The Content-Security-Policy does not change: no inline scripts or styles in the HTML, no `data:` URLs, nothing from other hosts.
- What handles iOS stays: safe areas, the height with the keyboard open, drafts that survive, and Enter that sends only with a real keyboard.
- Animations stop with "reduce motion".

## Done when

- Every screen above works in all three themes at 375 and 430px wide, in iPhone landscape, and at 1000 and 1440px wide.
- `make test` passes, with tests for the short times and for reading the stored theme.
- A real run with gohome was tried in WebKit with an iPhone profile and in a desktop browser. It included a steer, a queued message, an approval, a question and a subagent.
- The Screens part of PLAN.md matches the new UI.
- The user has tried it on their own iPhone. Emulation does not show everything there.

## Left to the builder

- How the CSS and components are split into files.
- Exact spacing, in steps of 4px, following the mockups.
- Icons for the other tools.
- Hover and pressed styles, made from the colours above.
