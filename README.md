# unichat-backend

> **Modified version.** This repository is a fork of [whyyor/tuimessenger](https://github.com/whyyor/tuimessenger),
> modified since December 2026 as the backend of [UniChat](https://github.com/Cruzadera/unichat). It adds pinned
> messages for API clients, and runs headless with only WhatsApp and Telegram: the terminal client, the AI agent and
> integration commands and the Slack, Instagram, Messenger and Signal bridges are removed. Like the original, it is
> released under the GNU AGPL, version 3 or later (see `LICENSE` and `THIRD_PARTY_NOTICES.md`).

A headless backend that runs the WhatsApp and Telegram bridges on your computer and serves them to UniChat through a
Matrix client API. It runs next to TuiMessenger without sharing data, port or service.

> ⚠️ Bridges carry a risk of the network flagging or banning your account. Proceed with caution.

## Run it

```sh
make build
./unichat-backend
```

It needs no terminal. On the first start it makes up a password for clients and saves it in `client-password` in its
data folder, readable only by your user. Clients log in to `http://127.0.0.1:28008` as `me` with it.
`-set-password` (in a terminal) replaces it with one you choose, and removes the file. Without a terminal,
`-password-stdin` does the same with the first line of standard input (at least 8 characters) and exits; the backend
must not be running:

```sh
printf '%s\n' "$PASSWORD" | ./unichat-backend -password-stdin
```

WhatsApp and Telegram accounts are connected from the client, or from a terminal with `-login whatsapp` or
`-login telegram`. Telegram needs app keys: a build may carry them (see [Building](#building)). Otherwise, or to use
your own, which take priority, create them at [my.telegram.org](https://my.telegram.org) and put them in `config.yaml`
in the data folder (readable only by you: `chmod 600`):

```yaml
telegram:
  api_id: 12345
  api_hash: 0123456789abcdef0123456789abcdef
```

Two backends must never use the same sessions, not even from a copy of the data folder.

## Keep it running

```sh
./unichat-backend service install    # starts with your login and restarts if it stops
./unichat-backend service status     # is it running, and does it answer
./unichat-backend service uninstall
```

This is the systemd user unit `unichat-backend.service` on Linux, and the launchd agent
`com.cruzadera.unichat-backend` on macOS.

## Where things are

| | macOS | Linux |
|---|---|---|
| Data (chats, sessions, media, `config.yaml`, `client-password`) | `~/Library/Application Support/unichat-backend` | `~/.local/share/unichat-backend` |
| Logs | `~/Library/Logs/unichat-backend` | the journal (`journalctl --user -u unichat-backend`) |

`./unichat-backend -h` lists every option.

## Security and privacy

- **No third-party server in between.** The bridges run on your computer and connect straight to WhatsApp and
  Telegram.
- **Not encrypted at rest.** Chats, media, network sessions and `client-password` sit unencrypted in the data folder,
  readable only by your user. Use full-disk encryption.
- **The backend only listens on this computer.** The API has no TLS, so it refuses a `-listen` address other machines
  can reach, unless you add `-allow-remote` on an already encrypted network.
- **Logs are detailed** and can include message details: read them before sharing them.

## Building

Go 1.27+ and a C compiler (cgo, for SQLite). Always build with the `goolm` tag (the Makefile does this); without it,
the build looks for the libolm C library.

```sh
make build
make test
make vet
```

To build Telegram app keys into the binary, pass them in the environment; never commit them. Anyone with the binary
can read them out of it.

```sh
TELEGRAM_API_ID=… TELEGRAM_API_HASH=… make build
```

Telegram lists the logged-in device as "UniChat". Clients read the backend's version (`com.tuimessenger.server`) and
features, such as pinned messages (`com.tuimessenger.pinned`), from `/_matrix/client/versions`.

## Credits and license

Built on [tuimessenger](https://github.com/whyyor/tuimessenger) by its authors, and on the
[mautrix](https://github.com/mautrix) WhatsApp and Telegram bridges and the
[mautrix-go](https://github.com/mautrix/go) library.

Licensed under the GNU Affero General Public License, version 3 or (at your option) any later version (see `LICENSE`).
