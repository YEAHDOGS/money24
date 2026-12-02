# Money 24 as a server

One machine runs Money 24 for good: the news service, the trading runner and the pages. Today that is a
Linux box at home; later it can be a rented one (Amazon EC2). Everything else (this PC's browser or app,
the phone) is a window into it, over the owner's private network (a tailnet). See
[Only on the private network](#only-on-the-private-network). The older way in, a Cloudflare tunnel
behind Access, is described below and still works for a machine set up with a tunnel token.

```
phone, PC  →  money24.dogs.red/desk  →  Cloudflare Access (email PIN)  →  the Worker  →  the tunnel
           →  the server: newsd (news), m24d (runner, plays, AI asks), the AI apps signed in there
```

It installs with one command, starts at boot, restarts anything that stops, and keeps itself on the
newest **signed release** with no one touching it. A release that will not run is rolled back on its own.

## Moving to the spare desktop

On **this PC** (the one running Money 24 now):

```powershell
npm run forever -- --stop        # stop it, so the data is still while it is packed
npm run forever -- --uninstall   # and never start it here again: two runners must not share the tunnel
npm run server -- pack           # writes money24-move.tar.gz: .env, the data, and files .env points to
```

`money24-move.tar.gz` holds your secrets (the tunnel token, broker keys, the Telegram session). Carry
it on a USB stick or over SSH, and delete it once it is restored.

On the **spare desktop**, signed in as the Windows user that will run Money 24:

```powershell
winget install --id Git.Git -e
git clone https://github.com/YEAHDOGS/money24
cd money24
powershell -ExecutionPolicy Bypass -File deploy\install.ps1 -From D:\money24-move.tar.gz
```

`install.ps1` installs what is missing with winget (Git, Node.js LTS, Go, cloudflared), restores the
packed file, then runs `node scripts/server.js install`:

1. **Pins the release key** in `%AppData%\Money24\release-signers` and prints its fingerprint. Compare
   it with this PC's: `npm run release -- --key`.
2. **Builds the newest signed release**. The first build takes a few minutes; later ones take seconds.
3. **Registers the `Money24` logon task**, which runs the launcher with no window, and sets the PC to
   never sleep on mains power.
4. **Starts it.** The desk is at http://127.0.0.1:8025/desk/ there, and at money24.dogs.red/desk from
   anywhere once the tunnel is up.

Two settings on the spare desktop finish the job:

- **Sign in automatically** after a reboot (a power cut, a Windows update). The task starts at logon, and
  the tray icon shows on that desktop. Sysinternals Autologon stores the password encrypted.
- **Sign in to the AI apps** there, once each (docs/AI.md): `claude`, `codex login`, Antigravity,
  and `npm install -g opencode-ai`. Then `cd engine && go run ./cmd/m24d --ai-check`.

Then **SSH**, for when you want a terminal on it: Settings → System → Optional features → OpenSSH
Server, then `Start-Service sshd; Set-Service sshd -StartupType Automatic`. Key logins only.

## Linux (and EC2 later)

```sh
git clone https://github.com/YEAHDOGS/money24 && cd money24
sh deploy/install.sh --from ~/money24-move.tar.gz
```

`install.sh` needs git, curl, tar and ssh-keygen. It installs Node.js LTS and Go into
`~/.local/share/money24-tools` when they are missing or too old, from nodejs.org and go.dev over HTTPS,
each archive checked against its published SHA-256. It needs no root. It writes the systemd user unit
`money24.service` and turns on lingering, so Money 24 starts at boot with nobody logged in. x86-64 and
ARM (Graviton) both work.

On EC2: a `t4g.medium` (4 GB: the services and the AI apps together need a few) on Ubuntu 24.04. No
public port is needed, since the tunnel dials out.
Open only SSH in the security group, from your own address. Install cloudflared from Cloudflare's
package repository. The AI apps sign in without a browser: `claude setup-token`,
`codex login --device-auth`, and OpenCode's free models need no account.

Day to day: `systemctl --user status money24`, `journalctl --user -u money24 -f`, and the logs in `.run/logs/`.

## Docker (Debian, Ubuntu, Windows 11)

The same services as containers: the runner with the desk pages built in, the news service, and the Cloudflare
tunnel. `docker-compose.yml` at the repo root, `deploy/Dockerfile` for the images. The three share one network
(the runner owns it), so they see each other on `127.0.0.1` exactly as they do natively and the tunnel's origin in
the dashboard stays `http://127.0.0.1:8025`. No port is published beyond the machine's own loopback.

On a Debian-based box (best) install Docker Engine and its compose plugin from Docker's own apt repository, then:

```sh
git clone https://github.com/YEAHDOGS/money24 && cd money24
cp .env.example .env            # fill it in; add M24D_TUNNEL_TOKEN and COMPOSE_PROFILES=tunnel for the tunnel
docker compose up -d --build    # first build takes a few minutes
sh deploy/docker-update.sh      # pins the release key (compare the fingerprint) and moves to the newest signed release
```

Add `*/10 * * * * /path/to/money24/deploy/docker-update.sh >> ~/money24-update.log 2>&1` to the crontab and it stays
on the newest signed release by itself, going back to the old one if the desk does not answer. A push to master
never deploys here either: only a tag signed by the pinned key does. Windows 11 works the same way with Docker
Desktop (WSL 2 backend, Linux containers), but a Debian box has fewer moving parts for something that runs for good.

Data lives in the named volumes `money24_trading-data` and `money24_news-data`, so rebuilding or updating never
touches it. Back them up with `docker run --rm -v money24_trading-data:/d -v "$PWD":/b alpine tar czf /b/trading.tgz -C /d .`.
Key files `.env` points to (a Kalshi `.pem`) go in `./secrets/` and are read at `/secrets/` in the container.

**What Docker does not give you: the AI apps.** The AI asks (docs/AI.md) run `claude`, `codex` and the others
as programs signed in on the machine, and the images do not contain them. Everything else works: news, plays,
the desk, paper trading, the scoreboard. For the AI asks too, use the native install above (`deploy/install.sh`),
which runs beside the machine's own sign-ins, rolls back on its own and is the better fit for this box. Pick one:
the two must not run on the same machine, since they would fight over the same ports and tunnel.

## Only on the private network

The desk can be reachable from the owner's own devices and from nowhere else: the server joins a private
network (Tailscale), and only devices signed in to that network can open it. Nothing is published on the
internet, and no Cloudflare tunnel runs.

On the server (as root; `NAME` is the server's name on the tailnet, as `tailscale status` shows it):

```sh
tailscale serve --bg --https=8025 http://127.0.0.1:8025   # HTTPS on the tailnet only, to the runner on loopback
```

and in the server's `.env`, so the runner answers to that name and lets its own pages there change things:

```sh
M24D_PUBLIC_HOST=NAME:8025
M24D_ORIGINS=http://tauri.localhost,https://tauri.localhost,tauri://localhost,https://NAME:8025
```

Restart Money 24 (`node scripts/forever.js --stop`, then start it again). A firewall on the tailnet
interface has to let port 8025 in. The desk is then at `https://NAME:8025/desk/` on every device signed
in to the tailnet:

| Device | How |
|---|---|
| Browser, phone or PC | open `https://NAME:8025/desk/` |
| Desktop app | account panel → Desktop app → **Server address**, once; it opens there from then on |
| Phone app | Plays → Runner settings → the same address without `/desk/` |

The runner still listens on `127.0.0.1` only. A device that is not on the tailnet gets no answer at all,
and a web page on any other site is refused by the runner's origin check. The server's name is never
written in this repo: it lives in the server's `.env` and in each app's own settings.

## Updates

**A push to master does not deploy.** A release does, and only the owner's PC can make one:

```sh
npm run release       # signs a release tag for master as it is on GitHub, and pushes the tag
```

Every server checks GitHub every 5 minutes (`M24_UPDATE_MINUTES` in `.env`; `off` checks only when
asked). When it finds a newer release:

1. **It checks the signature** against the key it pinned at install. An unsigned tag, a tag signed by any
   other key, an old release pushed again under a new name, or anything older than what runs is ignored
   and logged.
2. **It builds it beside the running release**, in `.run/stage`: its exact packages (`npm ci` checks every
   one against `package-lock.json`, and runs no package scripts), both services and the pages. The
   services keep running meanwhile. A release that does not build changes nothing.
3. **It switches**: the services stop, the new build takes the old one's place (the old one is kept in
   `.run/prev`), the checkout moves to the release, and the launcher starts the new supervisor. The desk
   is down for about a second.
4. **Probation.** For three minutes newsd and m24d must keep answering their health checks with no
   restart. If one crashes twice, or fails probation, it **rolls back on its own**: the previous build and
   checkout come back, and that release is never tried again. A supervisor that cannot even start is
   rolled back by the launcher.

| Command (on the server) | What it does |
|---|---|
| `node scripts/server.js status` | the release, the one it rolls back to, the last rollback, every service |
| `node scripts/server.js update` | check for a signed release now |
| `node scripts/server.js rollback` | go back to the release before |
| `node scripts/forever.js --stop` | stop everything (the logon task, or systemd, starts it again at boot) |

Over SSH those are all there is to it, and nothing needs SSH: a release reaches the server on its own.

### Why it cannot be spoofed

- The server trusts **one key, pinned outside the repo**. Nothing it fetches can change that key: a new
  key in a later checkout is reported and ignored. Changing it takes a person on the server: delete
  `release-signers` and install again.
- The private key lives **only on the owner's PC** (`~/.ssh/money24_release`). It is not on GitHub and not
  in CI. Someone who hijacked DNS, the network or the GitHub account could serve any code they like,
  and the server would not run it, because they cannot sign it.
- The signature covers the commit, and through it every file, `package-lock.json` and `go.sum`, so the
  packages are pinned by hash too.
- A release is never older than the one running (no downgrade to an old bug), and the name inside the
  signed tag must match the tag.

If the release key is lost, make a new one (`npm run release -- --setup`, commit
`deploy/release-signers`), then on each server delete `release-signers` and run install again.

## The AI apps live on the server

Money 24 asks Claude, ChatGPT, Gemini and OpenCode through their command-line apps, signed in with your
own plans (docs/AI.md). Those apps run where the runner runs, so they are **signed in on the server**,
not on the phone. The phone, and this PC, use them through the desk: **Ask Claude** on a play from the
phone runs Claude Code on the server and shows the answer on the phone.

It has to be the server: a phone cannot run those apps, and paying for API keys instead is off the
table. The server also has to answer a news story in seconds while the phone is in your pocket.

## What runs where

| Where | What |
|---|---|
| The server | `server.js run` (launcher) → `forever.js` (supervisor) → newsd, m24d, cloudflared; the AI apps; the data in `%AppData%\Money24` or `~/.config/Money24` |
| `.run/` | the running build, `prev/` (rollback), `stage/` (the next release), `release.json`, `logs/` |
| Cloudflare | Access, the Worker and the tunnel: they carry the desk to the phone and store nothing |
| This PC | the release key, the code, and a browser or the app pointed at the desk |
