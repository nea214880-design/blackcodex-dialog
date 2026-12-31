# BLACK CODEX DIALOG 0.8

A self-hostable messenger for friends and small teams. DIALOG supports direct and group chats, contacts, attachments and calls. [Русский README](README-RU.md)

## Try the beta

- **[Open the web app](https://dialog.blackcodexvoice.xyz)** in your browser. The “First 50” pilot opened on 30 December 2026 for up to 50 **new** accounts. Existing accounts do not use those places. New users must confirm their email; registration closes when the limit is reached.
- **[Download Windows x64 Portable (ZIP, UNSIGNED)](https://github.com/nea214880-design/blackcodex-dialog/releases/download/v0.8.0-beta.3/DIALOG-0.8.0-beta.3-Windows-x64-Portable-UNSIGNED.zip)**. Extract the entire ZIP into its own folder and open `BlackCodexDialog.exe`. No installer is needed. The default destination is the hosted DIALOG service; you can also select your own server.
- [Linux amd64 server runtime (.tar.gz)](https://github.com/nea214880-design/blackcodex-dialog/releases/download/v0.8.0-beta.3/DIALOG-0.8.0-beta.3-SERVER-LINUX-AMD64.tar.gz) · [SHA-256 checksums](https://github.com/nea214880-design/blackcodex-dialog/releases/download/v0.8.0-beta.3/SHA256SUMS.txt) · [Release notes](https://github.com/nea214880-design/blackcodex-dialog/releases/tag/v0.8.0-beta.3). The runtime archive is not an OCI image or a complete Docker deployment. A local self-host needs the repository's deployment scripts and dependencies.

**Windows safety:** the Portable package has no Authenticode signature. Check its SHA-256 against the release checksum before extracting it. If SmartScreen or Defender blocks it, stop and use the web app. **Setup.exe is not published**: SmartScreen blocked the native installer test, so installation and uninstallation were not accepted. The project does not have a SignPath signature or approval.

## What works

- Direct and group messages, contacts, reactions, stickers (including 12 New Year Cyberravens), attachments and image preview.
- LiveKit voice, camera and screen sharing were exercised in 0.7. The beta.3 Windows check was narrower: sign-in to the hosted service and returning from the system tray; local FLAC, Opus/WebM and VP8 decoding with stock and replacement FFmpeg DLLs; Direct3D 11 hardware rendering on one Windows 11 / Intel Arc B580 system. It was not a new end-to-end Internet call test or a compatibility guarantee for other hardware.
- The UI includes local Onest fonts, light and dark themes, and Russian and English. DIALOG uses Go, PostgreSQL, React/TypeScript, Electron and LiveKit. TLS/WSS and WebRTC protect data in transit; DIALOG **does not provide end-to-end encryption**.

![Chat preview](docs/screenshots/chat-dark.png)

[Screenshots](docs/screenshots/README.md) use synthetic accounts, not production users.

## Self-hosting and development

Start with the [local self-host guide (EN)](docs/SELF-HOST-EN.md) or [RU](docs/SELF-HOST-RU.md). The repository's Docker profile is **loopback-only**, with registration closed and SMTP off by default. It is not the public pilot configuration. Use synthetic data for local evaluation. The pinned development images have unresolved security findings; do not expose this profile to the Internet. This release does not distribute OCI images.

[Build instructions (RU)](scripts/BUILD-RU.md) · [Architecture](docs/ARCHITECTURE.md) · [API](docs/API.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Privacy](PRIVACY.md)

CI is manual on the reviewed default branch and does not upload release artifacts. Automatic pull-request builds remain disabled pending build-tool remediation. See the [pre-publication gate record](docs/RELEASE-GATES.md) and [AUTH source audit](docs/SOURCE-AUDIT.md) for the scope of earlier checks.

Project-owned code: [AGPL-3.0-only](LICENSE). Third-party components retain their own licences: [scope](COPYRIGHT.md), [notices](THIRD-PARTY-NOTICES.md), [source SBOM](SBOM.cdx.json).
