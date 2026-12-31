# BLACK CODEX DIALOG 0.8 — open-source beta / source only

> **v0.8.0-beta.3 source beta — First 50:** email-verified public beta admission is operator controlled, starts closed, and has 50 new-user places. Includes the 12 New Year Cyberraven stickers. Windows links, including Open in the app, stay hidden until the accepted unsigned artifacts are published. Project web address: [dialog.blackcodexvoice.xyz](https://dialog.blackcodexvoice.xyz) (closed registration until the owner authorizes opening). One confirmation and one password-reset message were delivered in an isolated owner-observed test; no public deployment, open registration or binary approval is claimed.

> AUTH RC: isolated Gatekeeper candidate with email verification/password recovery and refreshed auth screens. New self-service registrations require email confirmation; SMTP is disabled by default. Previous source-only and binary approval gates are not superseded. Public registration remains closed. Public deployment and real production mail configuration must pass the remaining release gates. See [release gates](docs/RELEASE-GATES.md).

A self-hostable messenger for friends and small teams, with direct and group chats, voice calls and a web interface. Keep your service and message history on infrastructure you control.

**v0.8.0-beta.3: source-only beta, AGPL-3.0-only.** No downloadable server packages, Docker images, Windows executables or installers are distributed in this source tree. Binary distribution and public-facing deployment remain gated; trusted code signing is pursued separately. See the [release gates](docs/RELEASE-GATES.md) before considering installation.

- Direct and group messages, contacts, reactions, stickers, attachments and image preview.
- LiveKit-powered voice, camera and screen sharing (previously tested in 0.7; first native Portable launch and login confirmed; repeat launch blocked by SmartScreen).
- Local Onest font, light/dark themes, Russian and English UI.
- Go, PostgreSQL, React/TypeScript, Electron and LiveKit. TLS/WSS and WebRTC transport encryption, **not end-to-end encryption**.

[Русский README](README-RU.md) · [Architecture](docs/ARCHITECTURE.md) · [API](docs/API.md) · [Local self-host (EN)](docs/SELF-HOST-EN.md) · [Local self-host (RU)](docs/SELF-HOST-RU.md) · [Security](SECURITY.md) · [Privacy](PRIVACY.md)

![Chat preview](docs/screenshots/chat-dark.png)

Screenshots show synthetic test accounts from the accepted 0.7 UI, not production users. A clean loopback Docker installation, TLS, a closed registration boundary and API login were verified for the 0.8 candidate. This is not a public-service, WAN, complete Windows or media acceptance statement. Current pinned runtime dependencies have unresolved security findings; use the local profile for isolated development evaluation only and never with real user data. Do not expose it to the Internet.

Build from source: [local build and install (EN)](docs/SELF-HOST-EN.md), [BUILD-RU.md](scripts/BUILD-RU.md). CI is manual-only on the reviewed default branch and does not upload artifacts; automatic PR builds are disabled pending build-tool remediation. Windows packaging source is provided for review and local development; ready-made binaries are withheld. No signing endorsement or signature is claimed.

Project source license: [AGPL-3.0-only](LICENSE). See [scope and notices](COPYRIGHT.md).

[AUTH screens / Экраны авторизации](docs/screenshots/README.md) · [Login / Вход](docs/screenshots/auth-desktop-dark-login.png) · [Mobile registration / Регистрация](docs/screenshots/auth-mobile-light-register.png).

[Final AUTH source audit (30 Dec 2026)](docs/SOURCE-AUDIT.md).
