# GoMii
Webapp built based on GoHome

Just like the project name, `trash` in Go! 

GoMii runs [gohome](https://github.com/jhyoong/GoHome) sessions from a phone on your own network. It works in a desktop browser too. The design is in [PLAN.md](PLAN.md).

**Status:** everything under "In version 1" in PLAN.md works: chat, approvals, questions, subagents, pictures, and changing the model and mode. There are no notifications yet.

## Build

Needs Go 1.26 and Node 22.12 or newer. To run, it needs a gohome with control mode (`gohome --control`, protocol 1).

```
make          # web app and ./gomii
make test                                      # skips what needs gohome, if it is not in PATH
make test-gohome GOHOME=/path/to/gohome       # all Go tests, with the real gohome and a fake model
make -j3 test-container                        # all tests in the container, needs only Docker
```

`make test-container` fails in `TestMessageToAParkedSession` with gohome `v1.0.0-dev6`, the default in the image. This test needs a newer gohome. To use one, run `bash docker/dev.sh --build-only slim` in the gohome repo, and then:

```
make -j3 test-container GOHOME_IMAGE=gohome-dev:slim
```

## Deploy

GoMii and gohome run in a Docker container on your computer. You open GoMii from a phone or laptop. You can also run it [without Docker](#without-docker).

**GoMii gives shell access to the container, and the container can reach your network.** Keep GoMii on your own network or tailnet. Do not forward its port on your router, and do not use Tailscale Funnel.

| The agent can | The agent cannot |
|---|---|
| Change everything in `~/gomii`: its projects, sessions and settings | Read or change other files on the computer |
| Read the certificate key and the API keys in its settings | Change the certificate |
| Reach the internet, your home network and programs on this computer. On a Mac that includes programs that listen on `127.0.0.1` only | Use Docker or become root |

The sandbox protects your computer. It does not protect GoMii from its own agent, so read what you approve.

### 1. Install

Install Docker with Compose: [Docker Desktop](https://docs.docker.com/desktop/) on a Mac, where you also turn on "Start Docker Desktop when you sign in", or [Docker Engine](https://docs.docker.com/engine/install/) on Linux. Then make the folders:

```
mkdir -p ~/gomii/.gomii ~/gomii/.gohome/sessions ~/gomii/projects ~/gomii-certs
chmod 700 ~/gomii ~/gomii-certs
```

`~/gomii` is the home folder of the agent, `/home/gomii` in the container.

**Models.** Write `~/gomii/.gohome/settings.json`, or copy yours from `~/.gohome`. Keep only the models the agent needs, because it can read their API keys. In a container `localhost` is the container itself, so write `host.docker.internal` for a model server on the same computer.

**Projects.** Clone them from GitHub, and give the agent a name for its commits:

```
git clone git@github.com:me/app.git ~/gomii/projects/app
git config --file ~/gomii/.gitconfig user.name "GoMii agent"
git config --file ~/gomii/.gitconfig user.email agent@localhost
```

Do not clone from a folder on the same computer: git then shares files between both, and the agent could damage your original.

### 2. Get a certificate

Phones need HTTPS that they trust. Pick one way:

| Way | Good for | On the phone | Renewal |
|---|---|---|---|
| [Tailscale](#tailscale) (recommended) | Use at home and away | Tailscale app | A cron job |
| [mkcert](#mkcert) | Local network only, no accounts | Install and trust your CA | By hand, about every 2 years |
| [Your own domain](#your-own-domain) | You already have a domain | Nothing | acme.sh does it |

Each way ends with `~/gomii-certs/cert.pem` and `~/gomii-certs/key.pem`. GoMii reads both files for each new connection, so a renewed certificate needs no restart.

#### Tailscale

1. Install [Tailscale](https://tailscale.com/download) on the computer and the phone, and log in to the same tailnet on both.
2. On the [DNS page](https://console.tailscale.com/admin/dns) of the admin console, turn on MagicDNS and then HTTPS Certificates. The names of machines with a certificate become public in the certificate logs, so rename a machine first if its name is private.
3. Find the name and address of the computer:

   ```
   tailscale status --json | grep -A 2 CertDomains    # for example my-mac.tail1234.ts.net
   tailscale ip -4                                    # for example 100.101.102.103
   ```

4. On Linux only, let your user get certificates without `sudo`:

   ```
   sudo tailscale set --operator=$USER
   ```

5. Get the certificate:

   ```
   tailscale cert --cert-file ~/gomii-certs/cert.pem --key-file ~/gomii-certs/key.pem my-mac.tail1234.ts.net
   ```

   The App Store version of Tailscale for macOS runs in a sandbox and can write the files to its own folder in `~/Library/Containers`. The standalone version from the Tailscale website does not have this problem.

6. The certificate is valid for 90 days, and **Tailscale does not renew these files**. Add a weekly job with `crontab -e`, on one line. Cron needs full paths: `command -v tailscale` shows yours.

   ```
   0 12 * * 1 /usr/local/bin/tailscale cert --min-validity=720h --cert-file "$HOME/gomii-certs/cert.pem" --key-file "$HOME/gomii-certs/key.pem" my-mac.tail1234.ts.net
   ```

   This gets a new certificate when the old one has less than 30 days left.

Use the name in `hosts` and the Tailscale address in `GOMII_ADDRESS` in the next step. Then only your tailnet can reach GoMii, not the rest of your Wi-Fi.

#### mkcert

[mkcert](https://github.com/FiloSottile/mkcert) makes a certificate authority (CA) of your own. This example is for a computer with the name `my-mac.local` and the address `192.168.1.20`. Reserve that address in your router, so it does not change.

1. Make the CA and the certificate. List every name and address you will type in the browser:

   ```
   mkcert -install
   mkcert -cert-file ~/gomii-certs/cert.pem -key-file ~/gomii-certs/key.pem my-mac.local 192.168.1.20
   ```

2. Send `rootCA.pem` to the phone, for example with AirDrop. `mkcert -CAROOT` prints its folder.
3. Trust it on the phone:
   - **iPhone:** install the profile under Settings > Profile Downloaded. Then turn on full trust under Settings > General > About > Certificate Trust Settings. Both steps are needed.
   - **Android:** search for "CA certificate" in Settings and install the file.

**Never send `rootCA-key.pem`.** Whoever has it can fake any website for the devices that trust your CA. Without Docker the agent can read it too, so move this key off the computer when you have the certificate. You need it again to make the next one.

Use both names in `hosts` and `192.168.1.20` in `GOMII_ADDRESS` in the next step.

#### Your own domain

With a DNS challenge you get a real certificate for a local address. Nothing has to be reachable from the internet. This example uses [acme.sh](https://github.com/acmesh-official/acme.sh) and Cloudflare. It supports [many other DNS providers](https://github.com/acmesh-official/acme.sh/wiki/dnsapi).

1. Add an A record in your DNS: `gomii.example.com` to `192.168.1.20`. In Cloudflare, set it to "DNS only".
2. Make a Cloudflare API token that can edit the DNS of this zone only. acme.sh saves it in `~/.acme.sh`. Without Docker, the agent can read it there.
3. Get the certificate and install it:

   ```
   export CF_Token="..."
   export CF_Zone_ID="..."
   acme.sh --issue --server letsencrypt --dns dns_cf -d gomii.example.com
   acme.sh --install-cert -d gomii.example.com \
     --key-file ~/gomii-certs/key.pem --fullchain-file ~/gomii-certs/cert.pem
   ```

   acme.sh adds a daily cron job when you install it. The job renews the certificate and copies it to the same files.

Use the name in `hosts` and `192.168.1.20` in `GOMII_ADDRESS` in the next step.

### 3. Write the config

`~/gomii/.gomii/config.json`, with the paths **in the container**:

```json
{
  "hosts": ["my-mac.tail1234.ts.net"],
  "tlsCert": "/certs/cert.pem",
  "tlsKey": "/certs/key.pem",
  "projects": ["/home/gomii/projects/app"]
}
```

| Setting | Default | Meaning |
|---|---|---|
| `hosts` | required | Each name or address you type in the browser, without `https://`. GoMii refuses all others |
| `tlsCert`, `tlsKey` | none | Certificate and key file. Without both, GoMii serves plain HTTP |
| `projects` | none | Folders you can open. They must exist |
| `idleCloseMinutes` | `10` | When GoMii lets go of a session after its last run |
| `allowYolo` | `false` | Allow the mode without approvals |
| `listen` | `0.0.0.0:8443` | Address and port. Leave it out in the container |
| `gohome` | `gohome` | Path of gohome. Leave it out in the container |

Write full paths: `~` does not work in this file.

Then run `cp .env.example .env` in this folder and set where GoMii can be reached. Without this, only the computer itself can open it:

```
GOMII_ADDRESS=100.101.102.103
```

On Linux, also set `GOMII_UID` and `GOMII_GID` to the output of `id -u` and `id -g`. `.env.example` explains the other settings, such as limits and more packages for the agent.

Browsers send GoMii's login cookie to every HTTPS port of the same host name. A server there cannot change or approve anything with it, but it can read what GoMii shows. If other servers run under the same name, better give GoMii a name of its own.

### 4. Start it

```
make passwd     # at least 12 characters. It also logs out all devices
make up
```

Open `https://my-mac.tail1234.ts.net:8443` on the phone, with your own name. The port is part of the address. If it does not work, see [Problems](#problems).

| Command | Does |
|---|---|
| `make up` | Builds and starts GoMii, or updates it |
| `make down` | Stops it. Sessions, settings and projects stay |
| `make logs` | Follows the log |
| `make shell` | Opens a shell in the container. Run `gohome` there to use a session in the terminal |

- After a change in `config.json`: `make down up`.
- To update: `git pull` and `make up`.
- Stopping or updating GoMii ends a run. An open approval waits, and you can continue it. Both commands ask first when a session is open, also up to 10 minutes after its last run. `FORCE=1` skips the question.
- GoMii starts again with Docker, unless you stopped it.

### Get the agent's work

The container has no GitHub login. Fetch the commits into your own checkout, and read them before you run anything:

```
cd ~/code/app
git fetch ~/gomii/projects/app my-branch
git diff HEAD...FETCH_HEAD
```

Do not run code or `git` commands inside `~/gomii/projects` on the computer. The agent can change the hooks and settings there.

### Move to another computer

Sessions are in a Docker volume, not in `~/gomii`. Stop GoMii first, because an open approval is saved only then. Then pack them:

```
make down
docker compose run --rm --entrypoint tar gomii -czf sessions.tgz -C .gohome sessions
```

Copy `~/gomii` and `.env` to the other computer, and get a certificate there. Then:

```
make image
docker compose run --rm --entrypoint tar gomii -xzf sessions.tgz -C .gohome --wildcards 'sessions/*'
make up
```

To remove GoMii with its sessions, run `docker compose down --volumes` and delete `~/gomii`.

### Without Docker

GoMii then runs as you, and the agent can do what you can do. The advantages: the terminal and the phone share their sessions, and a run goes on when GoMii restarts.

1. Run `gohome` once in a terminal, so that it has its settings and a model. Then install GoMii. `~/.local/bin` must be in your `PATH`:

   ```
   make
   mkdir -p ~/.local/bin ~/.gomii
   chmod 700 ~/.gomii
   install -m 755 gomii ~/.local/bin/gomii
   ```

2. Get a certificate as above, and write `~/.gomii/config.json`. A shell alias does not work for `gohome`:

   ```json
   {
     "listen": "100.101.102.103:8443",
     "hosts": ["my-mac.tail1234.ts.net"],
     "tlsCert": "/Users/me/gomii-certs/cert.pem",
     "tlsKey": "/Users/me/gomii-certs/key.pem",
     "gohome": "/Users/me/bin/gohome",
     "projects": ["/Users/me/code/app"]
   }
   ```

3. Run `gomii passwd`, and try it with `gomii`.
4. Keep it running. Set `PATH` in the service file, because the agent runs its commands with it.

   **macOS:** put your user name in [deploy/gomii.plist](deploy/gomii.plist) in place of `YOU`. It starts when you log in.

   ```
   cp deploy/gomii.plist ~/Library/LaunchAgents/
   launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/gomii.plist

   launchctl kickstart -k gui/$(id -u)/gomii     # restart
   launchctl bootout gui/$(id -u)/gomii          # stop and unload
   tail -f ~/Library/Logs/gomii.log              # log
   ```

   **Linux:**

   ```
   mkdir -p ~/.config/systemd/user
   cp deploy/gomii.service ~/.config/systemd/user/
   systemctl --user enable --now gomii
   loginctl enable-linger                        # keep it running when you are logged out

   systemctl --user restart gomii                # restart
   journalctl --user -u gomii -f                 # log
   ```

   If GoMii starts before Tailscale, it stops. Both services start it again until it works.

To update: `git pull`, `make`, the `install` command, and a restart of the service.

## Problems

These commands show most problems. Use your own name:

```
curl -v https://my-mac.tail1234.ts.net:8443/                        # can this computer connect, and does it trust the certificate?
openssl x509 -in ~/gomii-certs/cert.pem -noout -dates -ext subjectAltName   # until when, and for which names?
```

### Certificate and TLS

| You see | Cause and fix |
|---|---|
| The browser says the name does not match (`ERR_CERT_COMMON_NAME_INVALID`) | The name in the address bar is not in the certificate. With a Tailscale or domain certificate, use the full name, not the IP address or the short name |
| The browser does not trust the certificate (`ERR_CERT_AUTHORITY_INVALID`) | With mkcert, the CA is not on this device, or on an iPhone the second trust step is missing |
| It worked on the computer but not on the phone | With mkcert, the phone needs the CA too. With your own domain, use the full chain file, not only the certificate |
| The certificate is expired | Run the `tailscale cert`, `mkcert` or `acme.sh` command again. Then check the cron job |
| `Client sent an HTTP request to an HTTPS server.` | Type `https://` in front of the address |
| `ERR_SSL_PROTOCOL_ERROR`, or curl error 35 | GoMii serves plain HTTP. Set `tlsCert` and `tlsKey`, and restart |
| Log: `TLS handshake error ... unknown certificate` | A device refused the certificate. See the first rows |
| `tls: private key does not match public key` | The two files are from different certificates. Make both again |
| `open /certs/cert.pem: no such file or directory` | The file is not in `~/gomii-certs`. Without Docker, write its full path in `config.json` |
| `permission denied` for `key.pem` | The file belongs to root, for example after `sudo tailscale cert`. Run `sudo chown $USER ~/gomii-certs/*.pem` |

Do not get used to clicking through the browser's warning. You could then send your password to another server without noticing.

### Connection and start

| You see | Cause and fix |
|---|---|
| `This address is not in "hosts" in config.json.` | Add the name from the address bar to `hosts`, and restart |
| The page does not load at all | Check that GoMii runs (`docker compose ps`), that `GOMII_ADDRESS` is set in `.env`, that Tailscale is connected on the phone, and that the firewall lets GoMii in |
| Your own domain is not found at home only | Many routers block public names with a local address (DNS rebind protection). Allow your domain in the router |
| `bind source path does not exist` | Make the folder that it names, see [Install](#1-install) |
| `can't assign requested address` or `cannot assign requested address` | The computer does not have the address in `GOMII_ADDRESS` or `listen`. Tailscale may be off, or the address changed. Then run `make up` again |
| `address already in use` or `port is already allocated` | Another GoMii or program uses the port. Stop it, or set `GOMII_PORT` |
| Vite: `http proxy error` with `ECONNREFUSED 127.0.0.1:8443` | Vite runs, but GoMii does not. Start it in a second terminal, see [Develop](#develop) |
| `no password is set` | Run `make passwd`. Without Docker, run `gomii passwd` as the user that runs GoMii |
| `json: unknown field` | A typing mistake in the name of a setting |
| A session from the terminal is not in the list | The container has its own sessions. Open them in a terminal with `make shell` and `gohome` |
| The agent does not find a tool | Add its Debian package to `EXTRA_PACKAGES` in `.env`, and run `make up`. Without Docker, add its folder to `PATH` in the service file |
| gohome is not found | Without Docker: write its full path in `gohome` |
| `Too many attempts` on a device that did not try | Docker hides the address of each device, so all share the delay after wrong passwords. Wait |

## Use

- **One run at a time.** Another session can start when the first one is done, stopped or put aside.
- **Terminal and phone.** Both can open the same session, but not at the same time. GoMii lets go of a session 10 minutes after its last run (`idleCloseMinutes`), or when you use another one.
- **Restart.** An open approval waits, and you continue it from the session list. A run at work ends with the container. Without Docker it goes on, and waits at its next approval.
- **Theme:** the gear on the session list has three. Each device keeps its own.
- **On the Home Screen (iPhone):** open GoMii in Safari, tap Share, then Add to Home Screen.

## Develop

`make dev` runs GoMii from your working tree in a container of its own, next to a deployed one. It uses plain HTTP and only this computer can reach it.

1. Make a home folder for it. Use a scratch project, and copy only the models you need for tests:

   ```
   mkdir -p ~/gomii-dev/.gomii ~/gomii-dev/.gohome/sessions ~/gomii-dev/app
   cp ~/.gohome/settings.json ~/gomii-dev/.gohome/
   ```

2. Write `~/gomii-dev/.gomii/config.json`:

   ```json
   {
     "hosts": ["localhost"],
     "projects": ["/home/gomii/app"]
   }
   ```

3. Start it, and keep this terminal open. Ctrl-C stops it:

   ```
   make dev-passwd     # the first time. Use a password that you use nowhere else
   make dev            # http://localhost:8443
   ```

4. To work on the web app, run Vite in a second terminal:

   ```
   cd web
   npm ci             # the first time
   npm run dev        # http://localhost:5173
   ```

Vite reloads the web app when you change it, and sends `/api` to `127.0.0.1:8443`. After a change in Go code, stop `make dev` and start it again.

If the deployed GoMii has no `GOMII_ADDRESS`, or `0.0.0.0`, both need the same port. Stop the deployed one first.

To use an unreleased gohome, run `bash docker/dev.sh --build-only slim` in the gohome repo, and set `GOHOME_IMAGE=gohome-dev:slim` in `.env`.

`make` still builds `./gomii` for this computer, for example to debug it. Its config is `~/.gomii/config.json`, see [Without Docker](#without-docker). **Listen on `127.0.0.1`** when you leave out the certificate.

The container has no sudo. Without Docker, GoMii takes a sudo password over HTTPS only. To try this, use a certificate, for example `mkcert -cert-file cert.pem -key-file key.pem localhost`, and open port 8443 without Vite.

### On a phone

`npm run dev` has its own name, "GoMii Dev", and an orange icon. You can have it on the Home Screen next to the deployed GoMii, and test changes on your home network without Tailscale.

**This is plain HTTP.** Anyone who can read your Wi-Fi traffic can get the password or the login, and with it a shell in the container. They can also read what GoMii shows. Stop it when you are done.

1. Add the address of your computer on the home network to `hosts`: `["localhost", "192.168.1.20"]`. Reserve it in your router.
2. Run `make dev` and `npm run dev`, and open `http://192.168.1.20:5173` on the phone.
3. On an iPhone, add it to the Home Screen as usual. Chrome on Android may add only a shortcut, because this is not HTTPS.

If you have a `~/gomii-dev` from before `make dev`, change `/root/app` to `/home/gomii/app` in its `config.json`. Its old sessions do not show.
