# GoMii
Webapp built based on GoHome

Just like the project name, `trash` in Go! 

GoMii runs [gohome](https://github.com/jhyoong/GoHome) sessions from a phone on your own network. The design is in [PLAN.md](PLAN.md).

**Status:** you can log in over HTTPS and install the app on the Home Screen. It cannot open gohome sessions yet: that needs gohome's control mode.

## Build

Needs Go 1.26 and Node 22.12 or newer.

```
make          # web app and ./gomii
make test
```

## Set up

1. Write `~/.gomii/config.json`:

   ```json
   {
     "hosts": ["gomii.home.example"],
     "tlsCert": "/path/cert.pem",
     "tlsKey": "/path/key.pem",
     "projects": ["/home/me/code/app"]
   }
   ```

   `hosts` lists each name or address you type in the browser. PLAN.md shows the other settings and three ways to get a certificate. A renewed certificate is used without a restart.

   Browsers send GoMii's login cookie to every HTTPS port of the same host name. A server there cannot change or approve anything with it, but it can read what GoMii shows. Better give GoMii a name of its own.
2. `gomii passwd` sets the password. It also logs out all devices.
3. `gomii` starts the server on port 8443. To keep it running, see the service files in [deploy](deploy).

## Develop

Leave out `tlsCert` and `tlsKey`, and GoMii serves plain HTTP. Then start `gomii`, and `npm run dev` in `web`. Vite listens on all addresses, port 5173.
