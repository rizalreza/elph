---
title: VM Credential Vault - Plan
type: feat
date: 2026-12-01
topic: vm-credential-vault
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# VM Credential Vault - Plan

## Goal Capsule

- **Objective:** The operator can connect to any maintained VM from one app on their Mac, without asking anyone for the password and without remembering which SSH key belongs to which VM.
- **Means:** A macOS app that stores VM credentials in a locally encrypted vault, runs the system `ssh` binary in its own terminal, and supplies the password through an askpass helper (KTD2).
- **Product authority:** Single user, single machine. No account, no backend, no sync.
- **Execution profile:** One pull request.
- **Stop conditions:** A VM whose fingerprint cannot be confirmed; a vault that fails to unlock.
- **Who finishes and ships:** `ce-work`.
- **Open blockers:** None.

## Product Contract

**Product Contract preservation:** unchanged. Implementation planning was added below it; no requirement, flow, acceptance example, or scope boundary was altered.

### Summary

A native macOS app with an encrypted local vault of VM credentials and a built-in terminal. The operator opens a VM from the app's list, the app connects over SSH with the stored password or the configured key path, and the session runs in a tab inside the app.

### Problem Frame

The operator maintains several VMs and sometimes loses the passwords. Today the fallback is to contact someone else who holds the password, so access depends on that person being available. The cost is not just the wait — it is that each lost password turns a routine operation into a conversation.

The same operator holds SSH keys for some VMs and must remember which key path pairs with which host. Nothing today records that pairing alongside the password.

### Requirements

**Vault and access**

- R1. The app stores VM credentials in a local vault encrypted with a master password the operator sets on first run; nothing in the vault is readable without it.
- R2. The vault is the authoritative record for each VM's password; the operator is expected to be the holder of those passwords.
- R3. The vault holds, per VM: a display name, host address, port, username, authentication method (password or key), the password or key path, and the confirmed host fingerprint.
- R4. The operator can add, edit, and delete VM entries; a deleted entry removes its credential from the vault.

**Connecting**

- R5. Selecting a VM opens an SSH session in a terminal tab inside the app, one tab per VM.
- R6. For a password VM, the app supplies the password to SSH through its askpass helper, without typing into the terminal, and also offers a copy button for that password as a fallback.
- R7. For a key VM, the app connects using the stored key path for that host, with no key path entered at connect time.
- R8. The app uses the macOS system `ssh` binary and the operator's existing SSH keys and agent; it does not implement the SSH protocol itself.

**Host verification**

- R9. The app reads existing host fingerprints from the system `~/.ssh/known_hosts` and treats a VM already listed there as trusted, with no prompt.
- R10. For a VM with no known fingerprint, the app shows the presented fingerprint and asks the operator to confirm once; the confirmation is stored in the app's own fingerprint store.
- R11. The app never writes to `~/.ssh/known_hosts`; confirmed fingerprints live in the app's own store, recorded through SSH's two-file known-hosts setting per KTD4.

**Session**

- R12. Multiple tabs may be open at once, each a separate SSH session.
- R13. Tabs and sessions live only while the app is open; closing the app or restarting the Mac ends them, with no session restoration.

### Key Decisions

- **Wrap the system `ssh` binary rather than implement the protocol** (session-settled: user-directed — chosen over a native SSH implementation: no protocol work, and existing keys and agent keep working). Governs R6, R7, R8.
- **Read system known-hosts, write to an app-owned store** (session-settled: user-directed — chosen over using `~/.ssh/known_hosts` for writes and over a fully separate store: keeps trust already established without modifying a file the terminal also uses). Governs R9, R10, R11.
- **Master password unlocks a local vault with no account or backend** (session-settled: user-directed — chosen over server-side accounts: one user, one machine, nothing to operate). Governs R1, R2.
- **The vault is the authoritative record, not a copy of someone else's password** (session-settled: user-directed — chosen over storing a mirror that could go stale: the operator becomes the holder and does not depend on others). Governs R2, R4.
- **A terminal inside the app, not a handoff to an existing terminal app** (session-settled: user-directed — chosen over opening Terminal/iTerm with a prepared command: everything stays in one window). Governs R5, R12.
- **No stale-password detection** (session-settled: user-directed — chosen over flagging a VM when login fails: the operator updates an entry by hand after a failure). Governs R2.

### Key Flows

- F1. Connect to a VM with a stored password
  - **Trigger:** The operator selects a password VM and chooses connect.
  - **Steps:** The app unlocks the vault if needed, starts an SSH session with the VM's host, port, username, and key settings, detects the password prompt, fills it from the vault, and resolves host verification per R9-R11.
  - **Outcome:** An authenticated session in a new tab.
  - **Covers:** R5, R6, R8, R9, R10, R11.

- F2. Connect to a VM with a key path
  - **Trigger:** The operator selects a key VM and chooses connect.
  - **Steps:** The app starts an SSH session using the VM's stored key path and resolves host verification per R9-R11.
  - **Outcome:** An authenticated session in a new tab, with no passphrase or key path typed.
  - **Covers:** R5, R7, R8, R9, R10, R11.

- F3. First connect to an unknown host
  - **Trigger:** The VM has no fingerprint in the system known-hosts or the app's store.
  - **Steps:** The app shows the presented fingerprint and waits for confirmation; on approval it stores the fingerprint and completes the connection; on rejection it stops the connection.
  - **Outcome:** A confirmed host whose fingerprint is remembered, or a connection that did not proceed.
  - **Covers:** R10, R11.

- F4. Add a VM
  - **Trigger:** The operator adds a VM.
  - **Steps:** The operator enters name, host, port, username, authentication method, and the password or key path; the app stores the entry in the vault.
  - **Outcome:** The VM appears in the list and can be connected.
  - **Covers:** R1, R3, R4.

### Acceptance Examples

- AE1. Password VM already in system known-hosts
  - **Covers:** R6, R9.
  - **Given:** A password VM whose host fingerprint is in `~/.ssh/known_hosts`.
  - **When:** The operator connects.
  - **Then:** No fingerprint prompt appears, and the password prompt is filled from the vault.

- AE2. Unknown host rejected
  - **Covers:** R10.
  - **Given:** A VM with no fingerprint in either store.
  - **When:** The operator rejects the fingerprint.
  - **Then:** The connection stops and the fingerprint is not stored.

- AE3. Password prompt the app does not recognize
  - **Covers:** R6.
  - **Given:** A server that asks for the password in an unfamiliar form.
  - **When:** The operator connects.
  - **Then:** The helper answers every password prompt with the stored password, and if the login still fails the operator uses the copy button or updates the entry.

- AE4. Key VM with no key path
  - **Covers:** R7.
  - **Given:** A VM set to key authentication with an empty key path.
  - **When:** The operator connects.
  - **Then:** The app uses the system's default key selection rather than failing.

### Scope Boundaries

**Deferred for later**

- Windows and Linux builds; macOS is the only target.
- SFTP, Docker, database management, dashboards, team sharing, port forwarding, proxy.
- Session restoration after the app closes or the Mac restarts.
- Detecting a stale password and prompting for a replacement.
- Syncing the vault to a second machine or a cloud drive.
- Master-password recovery: a forgotten master password means re-entering stored credentials by hand.

**Outside this product's identity**

- A general password manager. It stores VM credentials for SSH connections, not arbitrary secrets.
- A terminal emulator competing with iTerm2. It provides a terminal because connecting requires one, not as the product.

### Dependencies / Assumptions

- The macOS system `ssh` binary is present at `/usr/bin/ssh`; verified on this machine as OpenSSH 10.0p2.
- The operator's existing SSH keys and agent continue to work; the app does not replace them.
- `~/.ssh/known_hosts` exists with prior entries; verified on this machine.
- Password delivery depends on SSH routing password prompts through the askpass helper; where a server's prompt is not routed there, the operator uses the copy button or updates the entry.

### Success Criteria

- The operator connects to a maintained VM without asking anyone for the password.
- No password or key path is typed at connect time for a VM already stored in the vault.
- A VM whose fingerprint is in the system known-hosts connects with no fingerprint prompt.
- `~/.ssh/known_hosts` is unchanged after connecting to a new VM and confirming its fingerprint.

### Sources / Research

- [ssh-agent(1)](https://man.openbsd.org/ssh-agent) — the agent the app relies on rather than reimplementing.
- [ssh_config(5)](https://man.openbsd.org/ssh_config) — per-host key selection via `IdentityFile`/`IdentitiesOnly`, and the multi-file `UserKnownHostsFile` that keeps the system file untouched.
- [Keychain Services](https://developer.apple.com/documentation/security/keychain_services) — the macOS secret store available for the vault's master secret.
- [Djie Shell](https://github.com/masadjie/djie-shell) — the reference product; this plan takes only its vault and SSH-key ideas.

---

## Planning Contract

### Key Technical Decisions

- KTD1. **A testable Go core behind a Wails app.** Vault crypto, VM entries, askpass logic, fingerprint decisions, and session planning live in `internal/` packages; the Wails service and the xterm.js frontend only wire the UI to them. Rationale: behavior is provable with `go test` without a UI test runner.
- KTD2. **Password delivery through an askpass helper, not terminal prompt parsing** (session-settled: user-approved — proposed with the tradeoff shown and assented: more reliable than reading terminal text, at the cost of never typing into the terminal directly). Governs R6, R7, R8. `ssh` is launched with `SSH_ASKPASS_REQUIRE=force` and `SSH_ASKPASS` pointing at the app binary, which doubles as the helper because ssh passes only the prompt as an argument and the handoff variable identifies the child. The helper receives only a per-session `0600` file path and a session identifier in the environment; the app writes that VM's password to the file before launch and removes it when the session exits or is closed, so ssh can answer a prompt that arrives after launch. The master password never reaches `ssh` or the helper.
- KTD3. **The vault is an encrypted file unlocked per launch, not a Keychain item** (session-settled: user-approved — chosen over Keychain/Touch ID: no OS-store dependency and one master password at each launch). Governs R1. The master password derives a key through a memory-hard KDF (Argon2id or scrypt) with an explicit cost parameter stored alongside the salt; unlock re-derives from that stored parameter. The vault file holds only ciphertext plus salt, parameters, and a verification blob.
- KTD4. **Fingerprints are verified with `ssh-keyscan`, then enforced by `ssh` against a two-file known-hosts setting** (session-settled: user-approved — chosen over parsing SSH's own verification prompt: works without prompt parsing and leaves the system file untouched). Governs R9, R10, R11. Sessions run with `UserKnownHostsFile` naming the app's store first and the system file second. After the operator confirms, the app writes every host key `ssh-keyscan` returned for that host and port into the app store, then runs the session with `StrictHostKeyChecking=yes`, so `ssh` accepts only the confirmed keys and never writes the system file.
- KTD5. **Wails with an xterm.js terminal surface.** Rationale: a native macOS window with Go as the backend, and the terminal is rendered by xterm.js in the app's webview. `ssh` runs under a pseudo-terminal owned by the Go process, so its output streams to the tab and closing the tab ends the process.
- KTD6. **Go tests as the verification harness** (session-settled: user-directed — chosen over a UI test runner: works without Xcode and proves behavior directly). Governs the Verification Contract. Each unit's behavior is covered by `go test ./...` checks that fail on the first violation.

### High-Level Technical Design

The app is four cooperating pieces around the system `ssh` binary. The operator's master password never leaves the app process. The askpass helper is a separate executable built from core-library logic; the app hands it one VM password through a `0600` temp file whose path and the session identifier travel in the launch environment, and removes the file once the session starts. `ssh` receives the password only on the helper's stdout.

```mermaid
flowchart TB
  subgraph app [VM Vault app]
    UI[VM list and terminal tabs]
    Vault[Encrypted vault]
    Helper[Askpass helper executable]
    Store[App fingerprint store]
    Handoff["0600 password file, per session"]
  end
  Known["~/.ssh/known_hosts (read only)"]
  SSH["/usr/bin/ssh"]

  UI -->|unlock| Vault
  Vault -->|writes one password| Handoff
  UI -->|launch session| SSH
  SSH -->|SSH_ASKPASS| Helper
  Helper -->|reads password| Handoff
  UI -->|writes confirmed keys| Store
  SSH -->|reads fingerprints| Known
  SSH -->|reads, strict| Store
```

Connect sequencing: the app unlocks the vault and resolves whether the host is already trusted in the system file or the app store, matching plain and `[host]:port` entries and hashed hostnames. If not trusted, it runs `ssh-keyscan` for the VM's host and port and puts every returned key to the operator. On confirmation the app writes those keys into the app store and launches `ssh` with strict checking against the two-file setting. On rejection the session is never started.

---

## Implementation Units

### U1. Go and Wails scaffold

- **Goal:** A buildable Go module with a Wails app, a Wails-bound service, and test packages for every core concern.
- **Requirements:** Supports the Verification Contract for R1-R13.
- **Dependencies:** None.
- **Files:** `go.mod`, `main.go`, `service.go`, `wails.json`, `frontend/`
- **Approach:** Declare one Go module with `internal/vault`, `internal/hosttrust`, `internal/scan`, and `internal/session`, plus the Wails service in the main package. The app binary doubles as the askpass helper: `main` dispatches on the handoff variable before any GUI starts. Each internal package carries its own `go test` checks, so every later unit adds tests alongside its code.
- **Patterns to follow:** None exist yet; this unit sets the conventions.
- **Test scenarios:**
  - Happy path: `go build ./...` succeeds and `go test ./...` passes.
  - Error path: a deliberately failing check makes `go test` fail and names the check.
- **Verification:** `go build ./...` completes and `go test ./...` passes.

### U2. Encrypted vault with master password

- **Goal:** Credentials persist encrypted and are readable only after the master password unlocks them.
- **Requirements:** R1, R2, R3, R4
- **Dependencies:** U1
- **Files:** `internal/vault/vault.go`, `internal/vault/crypto.go`, `internal/vault/vault_test.go`
- **Approach:** First run sets a master password; later runs derive a key from it plus a stored salt and verify the result against a stored verification blob before accepting the password. The vault file is written atomically, so an interrupted save cannot leave a half-written vault. Vault contents are decrypted into memory only while unlocked.
- **Test scenarios:**
  - Happy path: a vault created with password A opens with A and returns the stored entries.
  - Error path: opening with password B fails and reports a wrong-password result rather than a corrupt-vault result.
  - Edge case: an empty vault opens and lists zero entries.
  - Edge case: a deleted entry's password is absent from the reopened vault.
  - Edge case: a save interrupted before completion leaves the previous vault intact.
- **Verification:** The harness proves each scenario above; a vault file on disk shows no readable password text.

### U3. VM entries and their editor

- **Goal:** The operator can add, edit, and delete VMs with all fields R3 requires.
- **Requirements:** R3, R4, R6
- **Dependencies:** U2
- **Files:** `internal/vault/entry.go`, `internal/vault/entry_test.go`, `frontend/src/main.js`
- **Approach:** Validation rules live in the core library, not the view: host and username are required, port must be a valid number, and an authentication method determines which credential field is required. The copy button reads the same vault value the askpass handoff writes to disk, so there is one source for a VM's password.
- **Test scenarios:**
  - Happy path: a complete password VM entry validates and round-trips through the vault.
  - Edge case: an entry with an empty host or username is rejected with the offending field named.
  - Edge case: a port outside 1-65535 is rejected.
  - Edge case: a key VM with an empty key path validates and connects with default key selection (Covers AE4).
- **Verification:** The harness proves validation and round-trip behavior; the app lists entries from the vault.

### U4. Askpass helper and password delivery

- **Goal:** A password VM connects without the operator typing its password.
- **Requirements:** R6, R8
- **Dependencies:** U2, U3
- **Files:** `main.go` (helper dispatch), `internal/session/plan.go`, `internal/session/pty.go`, `internal/session/session_test.go`, `internal/session/pty_test.go`
- **Approach:** Session planning produces the `ssh` invocation and its environment. For a password VM it writes that password to a fresh `0600` temp file, then passes the file path and a session identifier through the launch environment alongside `SSH_ASKPASS` and `SSH_ASKPASS_REQUIRE=force`. The helper reads only that file, writes the password to stdout with no trailing decoration, and exits non-zero when the file is missing or empty. Key VMs get no askpass environment; their key path is passed as an identity file, so any key passphrase prompt reaches the terminal.
- **Execution note:** Prove the environment and argument shape in the harness before wiring it to the terminal; the terminal adds no logic of its own.
- **Test scenarios:**
  - Happy path: a password VM's planned environment names the helper, forces askpass, and points at a `0600` password file.
  - Happy path: the helper returns exactly the password in its file, byte for byte.
  - Error path: the helper exits non-zero when its password file is missing or empty, so `ssh` reports a failed login rather than an empty password.
  - Edge case: a key VM's plan carries the identity file and no askpass environment.
  - Edge case: a password containing spaces or a trailing newline is returned unchanged.
- **Verification:** The harness proves the plan and helper behavior; a real connect against a test VM succeeds without typing.

### U5. Fingerprint verification and app-owned store

- **Goal:** Unknown hosts are confirmed once by the operator and remembered without touching the system file.
- **Requirements:** R9, R10, R11
- **Dependencies:** U2, U4
- **Files:** `internal/hosttrust/hosttrust.go`, `internal/hosttrust/hosttrust_test.go`, `internal/scan/scan.go`, `frontend/src/main.js`
- **Approach:** Trust resolution reads the system known-hosts and the app store before deciding whether to prompt, matching plain entries, `[host]:port` entries, and hashed hostnames so an already-trusted VM never prompts. When prompting, `ssh-keyscan` supplies the keys to display. Confirmation writes every returned key into the app store and launches with strict checking per KTD4. Rejection stores nothing and the session is not started. A changed key on an already-trusted host is rejected by `ssh` itself and surfaced in the session tab.
- **Test scenarios:**
  - Happy path: a host listed in the system file resolves as trusted with no prompt (Covers AE1).
  - Happy path: an unknown host resolves as untrusted and triggers a prompt.
  - Edge case: a VM on a non-default port matches its `[host]:port` known-hosts entry instead of prompting.
  - Edge case: a hashed known-hosts entry still resolves as trusted.
  - Edge case: a host confirmed into the app store resolves as trusted on the next connect.
  - Error path: rejecting the fingerprint leaves the app store unchanged and starts no session (Covers AE2).
  - Integration: the session's known-hosts setting names the app store first and the system file second.
- **Verification:** The harness proves trust resolution and store contents; `~/.ssh/known_hosts` mtime is unchanged after confirming a new host.

### U6. Terminal tabs and session lifecycle

- **Goal:** Each VM connects into its own tab, and closing the app ends the sessions.
- **Requirements:** R5, R7, R8, R12, R13
- **Dependencies:** U4, U5
- **Files:** `service.go`, `internal/session/pty.go`, `frontend/src/main.js`
- **Approach:** Each tab hosts an xterm.js terminal bound to an ssh process the Go service runs under a pseudo-terminal. Output streams to the tab through Wails events; input and resizes go back to the PTY. Tabs are held in memory only, so nothing survives app termination. The master password is requested at launch before the vault is usable.
- **Test scenarios:**
  - Happy path: two VM connects produce two independent tabs.
  - Happy path: a key VM's session carries its stored identity file and no askpass environment.
  - Error path: a session whose process exits reports the exit rather than leaving a dead tab.
  - Edge case: a session closed by the operator ends its process and releases the tab.
  - Edge case: closing the app terminates every running session process.
- **Verification:** The harness proves session planning and tab bookkeeping; a manual run connects to a VM and shows a working shell.

---

## Verification Contract

- `go build ./...` — the module compiles.
- `go test ./...` — every check passes; this is the gate for U1-U6.
- `ls -l ~/.ssh/known_hosts` before and after confirming a new host — mtime unchanged proves R11.
- Manual: connect to one password VM and one key VM; both reach a shell with no password or key path typed.

---

## Definition of Done

- All six units' checks pass under `go test ./...`.
- The app launches, unlocks with the master password, and lists VMs from the vault.
- A password VM and a key VM each connect into their own tab without typing credentials.
- `~/.ssh/known_hosts` is unmodified by the app.
- Abandoned experiment code is removed; the harness carries only checks that assert current behavior.

## Deferred / Open Questions

Review items left for the author. They do not block implementation.

### From 2026-12-01 review

- **App-owned fingerprint store location and format** — U5 fingerprint store (P2, coherence, confidence 75)

  Implementers must pick a path and permissions for the app's fingerprint store, because SSH can write it and later read it only if that location exists and is writable under the operator's account. The plan fixes the format by requiring known-hosts format for the two-file setting, but not where the file lives.
  Change: name the store's path, permissions, and creation timing.

- **Askpass password file lifecycle** — U4 askpass helper (P2, security-lens, confidence 75)

  A password copied into a temp file outlives the session if nothing removes it, leaving a VM password on disk longer than intended. Removing the file once the session starts keeps the exposure window to the connect.
  Change: state that the app removes the per-session password file after the session launches.

- **Live SSH behavior is unproven by the harness** — Verification Contract (P2, scope-guardian, confidence 75)

  The harness proves the session plan and helper output but never runs a real connection, so `go test ./...` can pass while askpass forcing or strict host checking is misconfigured in practice. The manual connects are the only proof of the real path.
  Change: require the manual password-VM and key-VM connects as part of Definition of Done, not only as an optional check.

- **App bundle and SSH agent inheritance** — U6 session lifecycle (P2, adversarial, confidence 75)

  Launched from Finder, an app without a bundle does not inherit the operator's SSH agent socket, so agent-held keys stop working even though a shell launch hides the problem.
  Change: either produce a `.app` bundle that inherits the launch environment, or record which launch path is supported for this version. `wails build` produces a `.app` bundle, so the app ships as one.
