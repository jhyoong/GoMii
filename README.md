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
```

## Deploy

GoMii runs on the computer that has your code and gohome. You open it from a phone or laptop.

**GoMii gives shell access to that computer.** Keep it on your own network or tailnet. Do not forward its port on your router, and do not use Tailscale Funnel.

### 1. Install

First run `gohome` once in a terminal, so that it has its settings and a model. Then:

```
make
mkdir -p ~/.local/bin ~/.gomii
chmod 700 ~/.gomii
install -m 755 gomii ~/.local/bin/gomii
```

The commands below need `~/.local/bin` in your `PATH`.

### 2. Get a certificate

Phones need HTTPS that they trust. Pick one way:

| Way | Good for | On the phone | Renewal |
|---|---|---|---|
| [Tailscale](#tailscale) (recommended) | Use at home and away | Tailscale app | A cron job |
| [mkcert](#mkcert) | Local network only, no accounts | Install and trust your CA | By hand, about every 2 years |
| [Your own domain](#your-own-domain) | You already have a domain | Nothing | acme.sh does it |

Each way ends with `~/.gomii/cert.pem` and `~/.gomii/key.pem`. GoMii reads both files for each new connection, so a renewed certificate needs no restart.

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
   tailscale cert --cert-file ~/.gomii/cert.pem --key-file ~/.gomii/key.pem my-mac.tail1234.ts.net
   ```

   The App Store version of Tailscale for macOS runs in a sandbox and can write the files to its own folder in `~/Library/Containers`. The standalone version from the Tailscale website does not have this problem.

6. The certificate is valid for 90 days, and **Tailscale does not renew these files**. Add a weekly job with `crontab -e`, on one line. Cron needs full paths: `command -v tailscale` shows yours.

   ```
   0 12 * * 1 /usr/local/bin/tailscale cert --min-validity=720h --cert-file "$HOME/.gomii/cert.pem" --key-file "$HOME/.gomii/key.pem" my-mac.tail1234.ts.net
   ```

   This gets a new certificate when the old one has less than 30 days left.

Settings for `config.json`. With the Tailscale address in `listen`, only your tailnet can reach GoMii, not the rest of your Wi-Fi:

```json
"listen": "100.101.102.103:8443",
"hosts": ["my-mac.tail1234.ts.net"],
```

#### mkcert

[mkcert](https://github.com/FiloSottile/mkcert) makes a certificate authority (CA) of your own. This example is for a computer with the name `my-mac.local` and the address `192.168.1.20`. Reserve that address in your router, so it does not change.

1. Make the CA and the certificate. List every name and address you will type in the browser:

   ```
   mkcert -install
   mkcert -cert-file ~/.gomii/cert.pem -key-file ~/.gomii/key.pem my-mac.local 192.168.1.20
   ```

2. Send `rootCA.pem` to the phone, for example with AirDrop. `mkcert -CAROOT` prints its folder.
3. Trust it on the phone:
   - **iPhone:** install the profile under Settings > Profile Downloaded. Then turn on full trust under Settings > General > About > Certificate Trust Settings. Both steps are needed.
   - **Android:** search for "CA certificate" in Settings and install the file.

**Never send `rootCA-key.pem`.** Whoever has it can fake any website for the devices that trust your CA. The agent can read your files too, so move this key off the computer when you have the certificate. You need it again to make the next one.

Settings for `config.json`:

```json
"listen": "0.0.0.0:8443",
"hosts": ["my-mac.local", "192.168.1.20"],
```

#### Your own domain

With a DNS challenge you get a real certificate for a local address. Nothing has to be reachable from the internet. This example uses [acme.sh](https://github.com/acmesh-official/acme.sh) and Cloudflare. It supports [many other DNS providers](https://github.com/acmesh-official/acme.sh/wiki/dnsapi).

1. Add an A record in your DNS: `gomii.example.com` to `192.168.1.20`. In Cloudflare, set it to "DNS only".
2. Make a Cloudflare API token that can edit the DNS of this zone only. acme.sh saves it in `~/.acme.sh`, where the agent can read it.
3. Get the certificate and install it:

   ```
   export CF_Token="..."
   export CF_Zone_ID="..."
   acme.sh --issue --server letsencrypt --dns dns_cf -d gomii.example.com
   acme.sh --install-cert -d gomii.example.com \
     --key-file ~/.gomii/key.pem --fullchain-file ~/.gomii/cert.pem
   ```

   acme.sh adds a daily cron job when you install it. The job renews the certificate and copies it to the same files.

Settings for `config.json`:

```json
"listen": "0.0.0.0:8443",
"hosts": ["gomii.example.com"],
```

### 3. Write the config

`~/.gomii/config.json`, here for Tailscale:

```json
{
  "listen": "100.101.102.103:8443",
  "hosts": ["my-mac.tail1234.ts.net"],
  "tlsCert": "/Users/me/.gomii/cert.pem",
  "tlsKey": "/Users/me/.gomii/key.pem",
  "gohome": "/Users/me/bin/gohome",
  "projects": ["/Users/me/code/app"]
}
```

| Setting | Default | Meaning |
|---|---|---|
| `listen` | `0.0.0.0:8443` | Address and port. `0.0.0.0` means every network the computer is on |
| `hosts` | required | Each name or address you type in the browser, without `https://`. GoMii refuses all others |
| `tlsCert`, `tlsKey` | none | Certificate and key file. Without both, GoMii serves plain HTTP |
| `gohome` | `gohome` | Path of gohome. A shell alias does not work |
| `projects` | none | Folders you can open. They must exist |
| `idleCloseMinutes` | `10` | When GoMii lets go of a session after its last run |
| `allowYolo` | `false` | Allow the mode without approvals |

Write full paths: `~` does not work in this file. GoMii reads it only when it starts, so restart GoMii after a change.

Browsers send GoMii's login cookie to every HTTPS port of the same host name. A server there cannot change or approve anything with it, but it can read what GoMii shows. If other servers run under the same name, better give GoMii a name of its own.

### 4. Set the password and try it

```
gomii passwd     # at least 12 characters. It also logs out all devices
gomii            # stop it with Ctrl-C
```

Open `https://my-mac.tail1234.ts.net:8443` on the phone, with your own name. The port is part of the address. If it does not work, see [Problems](#problems).

### 5. Keep it running

Set `PATH` in the service file: the agent runs its commands with it.

**macOS:** put your user name in [deploy/gomii.plist](deploy/gomii.plist) in place of `YOU`, then:

```
cp deploy/gomii.plist ~/Library/LaunchAgents/
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/gomii.plist

launchctl kickstart -k gui/$(id -u)/gomii     # restart
launchctl bootout gui/$(id -u)/gomii          # stop and unload
tail -f ~/Library/Logs/gomii.log              # log
```

It starts when you log in, not when the Mac starts. GoMii cannot be reached while the Mac sleeps.

**Linux:**

```
mkdir -p ~/.config/systemd/user
cp deploy/gomii.service ~/.config/systemd/user/
systemctl --user enable --now gomii
loginctl enable-linger                        # keep it running when you are logged out

systemctl --user restart gomii                # restart
journalctl --user -u gomii -f                 # log
```

If GoMii starts before Tailscale, it cannot use the Tailscale address yet and stops. Both services then start it again until it works.

### Update

```
git pull
make
install -m 755 gomii ~/.local/bin/gomii
```

Then restart the service. A run goes on in the meantime.

## Problems

These commands show most problems. Use your own name:

```
curl -v https://my-mac.tail1234.ts.net:8443/                        # can this computer connect, and does it trust the certificate?
openssl x509 -in ~/.gomii/cert.pem -noout -dates -ext subjectAltName   # until when, and for which names?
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
| `open ~/.gomii/cert.pem: no such file or directory` | Write the full path in `config.json` |
| `permission denied` for `key.pem` | The file belongs to root, for example after `sudo tailscale cert`. Run `sudo chown $USER ~/.gomii/*.pem` |

Do not get used to clicking through the browser's warning. You could then send your password to another server without noticing.

### Connection and start

| You see | Cause and fix |
|---|---|
| `This address is not in "hosts" in config.json.` | Add the name from the address bar to `hosts`, and restart |
| The page does not load at all | Check that GoMii runs, that `listen` is not `127.0.0.1`, that Tailscale is connected on the phone, and that the firewall lets GoMii in |
| Your own domain is not found at home only | Many routers block public names with a local address (DNS rebind protection). Allow your domain in the router |
| `bind: can't assign requested address` | The computer does not have the address in `listen`. Tailscale may be off, or the address changed |
| `bind: address already in use` | Another GoMii or program uses the port |
| Vite: `http proxy error` with `ECONNREFUSED 127.0.0.1:8443` | Vite runs, but GoMii does not. Start it in a second terminal, see [Develop](#develop) |
| `no password is set` | Run `gomii passwd` as the user that runs GoMii |
| `json: unknown field` | A typing mistake in the name of a setting |
| gohome is not found | Write its full path in `gohome` |
| The agent does not find your tools | Add their folders to `PATH` in the service file |

## Use

- **One run at a time.** Another session can start when the first one is done, stopped or put aside.
- **Terminal and phone.** Both can open the same session, but not at the same time. GoMii lets go of a session 10 minutes after its last run (`idleCloseMinutes`), or when you use another one.
- **Restart.** A run goes on when GoMii stops. At the next approval it waits, and you continue it from the session list.
- **Theme:** the gear on the session list has three. Each device keeps its own.
- **On the Home Screen (iPhone):** open GoMii in Safari, tap Share, then Add to Home Screen.

## Develop

On your own computer you need no certificate. Leave out `tlsCert` and `tlsKey`, and GoMii serves plain HTTP. **Listen on `127.0.0.1`**, because the password is not encrypted then:

```json
{
  "listen": "127.0.0.1:8443",
  "hosts": ["localhost"],
  "gohome": "/Users/me/bin/gohome",
  "projects": ["/Users/me/code/scratch"]
}
```

```
make
./gomii passwd     # the first time
./gomii            # http://localhost:8443
```

To work on the web app, keep that running, and in a second terminal:

```
cd web
npm run dev        # http://localhost:5173
```

Vite reloads the web app when you change it, and sends `/api` to `127.0.0.1:8443`. After a change in Go code, run `make` and start `./gomii` again.

GoMii takes a sudo password over HTTPS only. To try this, use a certificate, for example `mkcert -cert-file cert.pem -key-file key.pem localhost`, and open port 8443 without Vite.

### On a phone, in a sandbox

`npm run dev` has its own name, "GoMii Dev", and an orange icon. You can have it on the Home Screen next to the deployed GoMii, and test changes on your home network without Tailscale.

This is plain HTTP: anyone who can read your Wi-Fi traffic can get the password or the login, and with it a shell. So run GoMii in the [gohome image](https://github.com/jhyoong/GoHome/blob/main/docs/DOCKER.md). That shell is then in a container and sees only the folders you mount.

The container does **not** encrypt anything, and these stay exposed:

- What GoMii shows, and the files in the project. Use a scratch project.
- The API keys in the copied `settings.json`. Copy only the models you need for tests.
- Your network and the internet, which the container can reach.

Use a password that you use nowhere else, and stop it when you are done.

1. Make a home folder for it, with its own settings and project:

   ```
   mkdir -p ~/gomii-dev/.gomii ~/gomii-dev/.gohome ~/gomii-dev/app
   cp ~/.gohome/settings.json ~/gomii-dev/.gohome/
   ```

   In a container, `localhost` is the container itself. For a model on your own computer, write `host.docker.internal` in the `baseURL` of the copy.

2. Write `~/gomii-dev/.gomii/config.json`. `192.168.1.20` stands for the address of your computer on the home network. Reserve it in your router. The project path is the one in the container:

   ```json
   {
     "hosts": ["localhost", "192.168.1.20"],
     "projects": ["/root/app"]
   }
   ```

3. Build GoMii for Linux and set a password. The second command only sets the password and then exits:

   ```
   CGO_ENABLED=0 GOOS=linux go build -o ~/gomii-dev/gomii ./cmd/gomii
   docker run -it --rm -v ~/gomii-dev:/root --entrypoint /root/gomii jhyoong/gohome:latest passwd
   ```

4. Start GoMii, and keep this terminal open:

   ```
   docker run -it --rm --init --name gomii-dev -p 127.0.0.1:8443:8443 \
     -v ~/gomii-dev:/root --entrypoint /root/gomii jhyoong/gohome:latest
   ```

   It is ready when it says `listening on http://0.0.0.0:8443`. Keep `127.0.0.1` in `-p`: only Vite needs to reach it. If a deployed GoMii listens on `0.0.0.0:8443`, stop that one first. One that listens on its Tailscale address can go on.

5. In a second terminal, run `npm run dev` in `web`. Then open `http://192.168.1.20:5173` on the phone. On an iPhone, add it to the Home Screen as usual. Chrome on Android may add only a shortcut, because this is not HTTPS.

After a change in Go code, stop the container with Ctrl-C, then build and start it again. Sessions and the password stay in `~/gomii-dev`.
