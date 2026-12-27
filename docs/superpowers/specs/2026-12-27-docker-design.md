# GoMii in Docker

Date: 2026-12-27. Status: waiting for approval.

**(call)** marks a choice made while writing this, not one the user asked for.

## Why

GoMii should be easy to set up and take down, and the agent should not have access to the whole computer. Today it is installed by hand as a launchd service and runs as the user, with everything the user can read. The dev sandbox in the README is a list of long manual commands.

## Goals

- One command to start, stop and update GoMii.
- The agent sees only its own home folder and its own clones of projects.
- Development and deployment use the same image, with separate data.
- It can move to another computer, macOS or Linux, by copying one folder and one settings file, after the sessions are packed into that folder.

## Not goals

- No change to the web app, the API or the Go server.
- No image on Docker Hub and no CI. The image is built locally. Both can come later.
- No limit on the network. The container can reach the internet and the home network, because the model servers are there.
- No move of old sessions. They stay in `~/.gohome` on the Mac.

## Accepted losses

- Sessions are not shared with gohome in the Mac terminal.
- A run does not survive a stop, restart or update of the container.
- No macOS tools for the agent.

## What would make this a failure

- The agent can change a file that is later run on the Mac without review.
- GoMii can be reached from the Wi-Fi when only the tailnet was meant.
- A stop loses a waiting approval or damages a session file.

## Files

| File | Purpose |
|---|---|
| `Dockerfile` | Builds the image |
| `.dockerignore` | Keeps `.git`, `node_modules`, `web/dist` and local files out of the build |
| `compose.yaml` | Services `gomii` and `gomii-dev` |
| `.env.example` | Settings for Compose. The real `.env` is not in git |
| `docker/run.sh` | Starts GoMii and stops it cleanly |
| `Makefile` | The commands below |

## Image

Three stages:

1. **Web:** Node 22, `npm ci` and `npm run build`.
2. **Go:** Go 1.26.12, builds `gomii` with the web app in it.
3. **Final:** starts from `GOHOME_IMAGE`, default `jhyoong/gohome:v1.0.0-dev6`. It adds `gomii`, Go, Node, `make`, `gcc` (for `go test -race`) and `procps` (for the clean stop).

- The gohome version is pinned, never `latest`. **(call)**
- To test an unreleased gohome, build `gohome-dev:slim` with GoHome's `docker/dev.sh --build-only slim` and set `GOHOME_IMAGE` to it.
- `EXTRA_PACKAGES` adds Debian packages. The agent cannot install any itself, because it is not root. **(call)**

## Data

One folder on the computer is the home folder in the container, `/home/gomii`:

```
~/gomii/                deployed
  .gomii/               config.json, auth.json, uploads
  .gohome/              settings.json, logs
  projects/GoMii/       clones, made by you
~/gomii-certs/          cert.pem and key.pem, mounted read-only as /certs
~/gomii-dev/            the same layout for development, without certificates
```

- **Sessions are in a Docker volume,** mounted at `.gohome/sessions`. File locks do nothing in folders that Docker Desktop shares with the Mac, so gohome could not see that a session is open, and two gohomes could write to it. This was found while building. `make down` keeps the volume. To move to another computer, the sessions are packed into a file in the home folder first.
- `auth.json` also has a lock, and stays in the shared folder. Without the lock, a login and a logout in the same few milliseconds could undo each other.
- Certificates are mounted as a folder, not as files, so a renewed certificate is seen without a restart.
- `config.json` uses container paths, such as `/home/gomii/projects/GoMii` and `/certs/cert.pem`. `listen` stays at its default, `0.0.0.0:8443`. Compose decides what is reachable.
- `settings.json` is a copy with only the models the agent needs. The agent can read its API keys.

### Projects

Clone from GitHub on the computer, into `~/gomii/projects`. Do not clone from a local folder: git then hard-links files, and the agent could damage the original.

To get the agent's work, fetch it into the real checkout and review it before running it:

```
git fetch ~/gomii/projects/GoMii <branch>
git diff HEAD...FETCH_HEAD
```

The container has no GitHub login. Do not run code or `git` commands inside the clone on the Mac, since its hooks and git settings can be changed by the agent.

## Sandbox

Both services have the same rules:

- User 1000, not root. On Linux, `.env` sets the user's own id, so file ownership is right.
- `cap_drop: ALL` and `no-new-privileges`.
- Limits of 4 GB of memory and 1024 processes, which `.env` can change. **(call)**
- No Docker socket, and no mounts except those above.

**What the agent can still reach:** the internet, the home network, and programs on the computer itself. With Docker Desktop that includes programs that listen on `127.0.0.1` only, for example a local database without a password.

**What this does not protect:** the agent runs as the same user as GoMii, as it does today. It can read the certificate key and the password hash, and with approval it can change `config.json`. The sandbox protects the computer, not GoMii from its own agent.

## Network

| Service | Published on | Protocol |
|---|---|---|
| `gomii` | `GOMII_ADDRESS:8443`, in `.env` | HTTPS |
| `gomii-dev` | `127.0.0.1:8443` | HTTP, reached through Vite |

`GOMII_ADDRESS` defaults to `127.0.0.1`, so a missing setting never opens GoMii to the network. **(call)** For Tailscale it is the Tailscale address. Both services can run at the same time then.

Docker Desktop hides the address of the client. All devices therefore share the delay after wrong passwords, and the log shows Docker's address.

## Stop

`docker/run.sh` runs GoMii and passes the stop signal on. When GoMii has ended, it sends SIGTERM to each gohome that is left and waits for it. By gohome's contract this parks an open approval and cancels a run at work, and the session file stays complete. Compose allows 30 seconds before it kills the container.

If GoMii crashes, the script does the same and exits with GoMii's exit code, and Docker starts the container again (`restart: unless-stopped`).

## Commands

| Command | Does |
|---|---|
| `make passwd` | Builds if needed, and sets the password |
| `make up` | Builds and starts, or updates |
| `make down` | Stops and removes the container. The data stays |
| `make logs` | Follows the log |
| `make shell` | Opens a shell in the container, for example to run `gohome` |
| `make dev` | Runs `gomii-dev` in the terminal until Ctrl-C |
| `make dev-passwd` | Sets the dev password |

`make up` and `make down` ask first when a gohome session is open. gohome does not say whether an open session is at work or idle, so the question can come up to 10 minutes after a run. `FORCE=1` skips it.

`make`, `make test` and `make test-gohome` stay as they are. Vite still runs on the computer with `npm run dev`.

## README

Docker becomes the main way to deploy. **(call)** The launchd and systemd steps stay as a short second way, because they are the only way to share sessions with the terminal. The long sandbox steps under "Develop" are replaced by `make dev`.

## Switching over on the Mac

The launchd service stays in use until the container has been tried on another port. Stopping the service and changing the certificate cron job are done by the user, or after they say yes. `~/.gomii` and `~/.gohome` are not changed.

The existing `~/gomii-dev` can be kept. Its project path in `config.json` changes from `/root/app` to `/home/gomii/app`, and its old sessions do not show, because gohome keeps them by path.

## Already tested

On this Mac, with Docker Desktop 4.43.2:

- A port published on the Tailscale address answers there, and not on `127.0.0.1` or the Wi-Fi address.
- gohome v1.0.0-dev6 starts and lists sessions as user 1000 with no capabilities.
- Files that user 1000 makes in a mounted folder belong to the Mac user.
- The container reaches model servers on the home network.

## Done when

- `make test` and `make test-gohome` pass inside the container.
- Login and a real run with an approval work in a browser.
- A stop at an open approval parks it, and it can be continued after `make up`.
- A stop during a run leaves a session that opens again.
- GoMii answers on the Tailscale address only.
- Docker comes back after a reboot of the Mac with GoMii running. The user tests this. If Docker starts before Tailscale, publishing the port can fail, and the README then needs a fix for it.
- Dev and deployed GoMii run side by side.
