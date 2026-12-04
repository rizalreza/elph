<p align="center"><img src="assets/elph-logo.svg" width="160" alt="elph"></p>

elph is a macOS desktop app that keeps VM credentials in a local encrypted vault and opens SSH
sessions in terminal tabs inside the app, so connecting never asks you for a password or a key
path you have already stored.

The app is written in Go (Wails backend) with an xterm.js terminal frontend. Each connection
opens its own terminal tab, and the session pane shows a server panel with the host's
specification (OS, kernel, CPU, uptime, IP) and live CPU, memory, disk, and network use.

## How it works

- **Vault.** Credentials are stored in a vault file encrypted with a master password you set on
  first run. The master password is stretched with Argon2id (cost parameters are stored with the
  salt so they can be raised later) and the vault is sealed with AES-256-GCM. Nothing is readable
  without the master password.
- **Connecting.** The app runs the system `/usr/bin/ssh` under a pseudo-terminal and streams it
  into a terminal tab. For a password VM the password is handed to ssh through an askpass helper
  — the app binary itself, started by ssh with the handoff variable set — reading a per-session
  `0600` file. For a key VM the key file the operator picks is passed as an identity file; the path is chosen
with a file picker and is required, so nothing is inferred from ssh's defaults.
- **Host verification.** Fingerprints already in `~/.ssh/known_hosts` are trusted with no prompt.
  An unknown host is scanned with `ssh-keyscan`, shown to you for confirmation, and written to the
  app's own known-hosts store. Sessions run with `StrictHostKeyChecking=yes` against the app
  store first and the system file second, so `~/.ssh/known_hosts` is never written.
- **Masking.** The sidebar masks each VM's host and port; the real value is in the tooltip. A
  password field in the editor starts masked and has a reveal toggle.
- **Groups.** Groups are managed in the app and start collapsed; click a group's header to expand
  or collapse it, and dropping a VM on a group opens it so the move is visible. create them with "+ Group", rename or delete them
  from a group's header, and file VMs into them. Drag a card onto another group's section to
  move it; an empty group name moves it back to the ungrouped section. Deleting a group keeps
  its VMs and their credentials, leaving them ungrouped. Groups are stored encrypted in the
  vault alongside the entries, not in a separate plaintext file.
- **Deleting.** Removing a VM asks for confirmation first, since the credential is deleted with
  it.
- **Sessions.** Tabs live only while the app is open; closing a tab or the app ends its session
  and removes its password file. A leftover file from a session killed with the app is swept at
  the next startup, before any new session writes its own.

## Where data lives

| Data | Location | Permissions |
|---|---|---|
| Vault (ciphertext only) | `~/Library/Application Support/elph/vault.json` | `0600`, directory `0700` |
| App fingerprint store | `~/Library/Application Support/elph/known_hosts` | `0600`, directory `0700` |
| Per-session password handoff | `~/Library/Application Support/elph/askpass/` | files `0600`, directory `0700`, removed after the session |
| System known-hosts (read only) | `~/.ssh/known_hosts` | never written by the app |

Nothing leaves the machine: there is no account, backend, or sync. The master password is never
stored, so a forgotten master password means re-entering stored credentials by hand.

Vault-level actions live in the settings menu at the top right. It currently holds Change master
password and Lock vault, leaving the sidebar to the per-VM actions (Connect, Edit, Delete); changing the password verifies the current one first, then re-encrypts
the vault under a new password with a fresh salt. The menu is built from a list of items, so
further settings can be added without touching the layout.

## Layout

- `service.go` — the Wails-bound backend: vault, trust resolution, sessions.
- `internal/vault` — encrypted vault, entry validation.
- `internal/hosttrust` — known-hosts parsing, trust resolution, the app's fingerprint store.
- `internal/scan` — `ssh-keyscan` wrapper.
- `internal/session` — ssh session planning, PTY process, askpass handoff.
- `frontend/` — the UI: VM list, editor, fingerprint prompt, terminal tabs.

## Running

Requirements: Go 1.24+, Node 18+, and the Wails CLI
(`go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2`).

```sh
wails dev      # live development
wails build    # build build/bin/elph.app
```

## Make and Docker

`make` lists the available targets. The native targets (`build`, `dev`, `test`, `vet`) use the
local toolchain; the `docker-*` targets wrap the same work in containers.

```sh
make build                 # macOS app bundle
make dmg VERSION=0.1.0     # macOS disk image at dist/elph-0.1.0.dmg
make test                  # go test ./...
make docker-test           # go vet + go test in a Linux container
make docker-build          # Linux runtime image with GTK, WebKitGTK, and openssh-client
make docker-linux-binary   # Linux binary copied out to ./dist
make docker-run            # run the containerised app on a host X server
make docker-run-headless   # run it against Xvfb inside the container (no host X server)
make docker-askpass        # smoke-test the askpass helper in the container
```

The `dmg` target builds the app and wraps it in a compressed disk image with an Applications
shortcut, so the image can be opened and the app dragged to `/Applications`. `VERSION` sets the
file name (default `dev`); the image is unsigned, so Gatekeeper asks for confirmation on first
launch until it is signed and notarized.

The app itself targets macOS; the Linux image exists so the Go tests, the build, and the
askpass path can be exercised without a Mac. A GUI launch needs an X server: `docker-run` uses
the host's (XQuartz on macOS), while `docker-run-headless` starts Xvfb inside the container so
the window is created with no host setup — there is no visible window that way, but the app
starts and runs. The vault and fingerprint store live in `~/.config/VMVault`, which both targets
mount as the `elph-data` volume so credentials persist between runs.

## Tests

```sh
go test ./...
```

The tests cover vault round-trips, wrong-password and corrupt-vault handling, entry validation,
known-hosts matching (plain, `[host]:port`, and hashed entries), the fingerprint store, session
planning, key-scan failures, group management, master-password changes, and a real process
running under the PTY the app uses. Live SSH behavior (askpass forcing and strict host checking)
still needs a manual connect to a VM.

## License

elph is released under the MIT License. See [LICENSE](LICENSE) for the full text.

