# Changelog

## v0.8.0-beta.3 — First 50 polish (source)
- Removed only the miniature emoji overlays from the New Year Cyberraven sticker picker. Sticker artwork, emotion metadata, search, sending, recents and delivered messages are unchanged.
- Windows distribution links are hidden unless the published-release manifest validates; when enabled the browser uses the 0.8 application protocol. The disabled source manifest does not advertise unpublished executables.
- Updated Windows package/version metadata while preserving application IDs and the 0.8 URI. The private packaging recipe verifies and omits the app-local Microsoft SDK D3D compiler DLL; supported native Windows system resolution, graphics, and LGPL replacement/decoding still require acceptance.
- The aggregate-only pilot monitor accepts the two exact verified Node binary locations without loosening its other guards. No auth, backend, database schema, call core or LiveKit changes.

## v0.8.0-beta.2 — First 50 (source only)
- Add 12 New Year Cyberraven stickers to the existing shared web/desktop catalog.
- Introduce operator-managed public beta capacity and fail-closed registration.
- Prepare gated direct Windows download links and a lightweight private 72-hour pilot monitor.
- Preserve a rolling mail-attempt cap with a protected password-reset reserve. Owner verified one confirmation and one password-reset message on an isolated local contour; no production mail or public registration is implied.
- Show a context-specific resend action after generic login failure rather than a permanent resend link on ordinary sign-in.
- Pin the one-shot LiveKit SDK bridge to the validated loopback origin and refuse all HTTP redirects with no SDK failover.
- Keep binary distribution and public registration blocked until their respective acceptance gates pass.

## 0.8 AUTH RC — final source audit
- Return an explicit 429 and Retry-After when the local sign-in admission limit rejects a request.
- Normalize server package archive metadata for byte-for-byte rebuild verification.
- Refresh the source-only dependency inventory and acceptance evidence.
- Keep Windows and public runtime distribution blocked pending separate security, licensing and release acceptance.

## 0.8 AUTH RC — Gatekeeper (isolated candidate)
- Add email verification for new self-service registrations and one-time password recovery.
- Refresh the auth-only screens, preserving the Calligraph messenger UI and local Onest.
- Add SMTP configuration for operators; delivery remains disabled by default.
- Production, LiveKit, public registration and publication remain untouched.
- Acceptance status is recorded separately; this is not a public release.

## 0.8.0-rc.1 — source-only open-source beta candidate
- Owner approved the GNU Affero General Public License v3 only (AGPL-3.0-only) for the project's own code.
- Prepare a source-based distribution, documentation, build workflow and release checks.
- Development dependency Vite updated 6.4.3 → 6.4.6 to address a known advisory; verified unchanged built UI CSS and JS.
- Windows packaging now separates the 0.8 profile, portable and installer identities from 0.6 R2/R3; updated Electron to 45.8.2 for upstream Chromium security fixes.
- Include exact FFmpeg/Opus source kits and expanded CycloneDX inventory. Windows native acceptance, binary redistribution and signing remain pending.
- Local Compose installer uses separate explicit IPAM networks and loopback ports; old R3 download removed.
- Verified isolated Docker/HTTPS and API login; no WAN or current media acceptance claimed. Source-only CI builds but does not upload executables, installers or server bundles.
- No new application features, backend or media protocol changes.

## 0.7 — Calligraph + image hotfix (accepted baseline)
- Local Onest variable font, refined typography and simplified labels.
- Installer unavailable message shortened on login and signup.
- Large image viewer on desktop double-click and mobile tap; Escape/close support.
- Core API and media bridge unchanged in these UI releases. Closed web beta updated and owner-confirmed; native Windows acceptance not completed.
- Restricted the optional npm build to reviewed immutable lock inputs and offline package extraction after digest/profile verification. Disabled automatic PR builds pending upstream npm toolchain remediation; see the source audit.
