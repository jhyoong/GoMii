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

## Set up

1. Write `~/.gomii/config.json`:

   ```json
   {
     "hosts": ["gomii.home.example"],
     "tlsCert": "/path/cert.pem",
     "tlsKey": "/path/key.pem",
     "gohome": "/full/path/to/gohome",
     "projects": ["/home/me/code/app"]
   }
   ```

   `hosts` lists each name or address you type in the browser. PLAN.md shows the other settings and three ways to get a certificate. A renewed certificate is used without a restart.

   Browsers send GoMii's login cookie to every HTTPS port of the same host name. A server there cannot change or approve anything with it, but it can read what GoMii shows. Better give GoMii a name of its own.
2. `gomii passwd` sets the password. It also logs out all devices.
3. `gomii` starts the server on port 8443. To keep it running, see the service files in [deploy](deploy). Set `PATH` there: the agent runs its commands with it.

## Use

- **One run at a time.** Another session can start when the first one is done, stopped or put aside.
- **Terminal and phone.** Both can open the same session, but not at the same time. GoMii lets go of a session 10 minutes after its last run (`idleCloseMinutes`), or when you use another one.
- **Restart.** A run goes on when GoMii stops. At the next approval it waits, and you continue it from the session list.
- **Theme:** the gear on the session list has three. Each device keeps its own.
- **On the Home Screen (iPhone):** open GoMii in Safari, tap Share, then Add to Home Screen.

## Develop

Leave out `tlsCert` and `tlsKey`, and GoMii serves plain HTTP. Then start `gomii`, and `npm run dev` in `web`. Vite listens on all addresses, port 5173.
