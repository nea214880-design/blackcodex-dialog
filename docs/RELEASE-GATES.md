# Release gates — DIALOG 0.8 AUTH RC (Gatekeeper)

This is the isolated AUTH successor to the source-only 0.8.0-rc.1 candidate. The earlier acceptance does not carry over automatically to changed authentication code. AGPL-3.0-only remains in effect for project-owned code; separate third-party rights remain in effect. No production authorization, public registration, external email delivery, repository publication or signature follows from staging this candidate.

| Gate | Policy |
|---|---|
| Source build and targeted auth security | Require clean build, actual database migration and concurrency/replay/expiry/session tests. Acceptance evidence is supplied with this candidate. |
| Web UI | Require auth-only visual and functional testing in both themes and mobile sizes, separately from owner approval. |
| Isolated self-hosting | Require loopback TLS and private DB; default registration closed and SMTP disabled. |
| SMTP | Local transport tests do not establish external provider eligibility, DNS alignment, deliverability or pricing. Real delivery awaits operator approval. |
| Migration/rollback | Back up database and blobs with verified hashes. Roll back to the untouched pre-migration slot or snapshot; do not silently downgrade an updated database. |
| Windows signing and distribution | BLOCKED from earlier stage: unsigned artifacts are private test candidates only; native relaunch was blocked by SmartScreen, exact LGPL redistribution verification and downstream D3DCompiler rights remain unresolved. Do not weaken OS security. |
| Pinned source build only | The npm 11.21.3 bundled by Node 24.24.0 contains vulnerable node-tar 7.5.22; this is **not** a general-purpose safe npm release. Only the exact reviewed manifest/lock pairs on Linux x64 are supported: validate each SRI tarball before use, reject unsafe entry classes/paths and install offline from a new private cache with lifecycle scripts disabled. Changed package inputs fail closed. No automatic PR workflow; manual, reviewed default branch only. npm init is not used. Reassess before accepting dependency updates or running other npm commands. |
| Existing runtime security | Prior pinned-OCI Critical/High findings remain open, even when the local authentication tests succeed. No Internet-facing deployment approval. |
| Windows toolchain | Earlier NSIS 3.11 builds are not for redistribution. The source recipe now pins matched Debian NSIS 3.13-1 compiler/stubs for [CVE-2026-42171](https://security-tracker.debian.org/tracker/CVE-2026-42171). The private Electron 45.8.2 reference is not the latest hardened desktop release: [45.8.3](https://releases.electronjs.org/release/v45.8.3) backports Chromium fixes. A new approved runtime, corresponding sources/notices, DLL replacement/decoding and native validation are required before Windows distribution. |
| SignPath Foundation | Eligibility and approval unconfirmed; application NOT SENT, no certificate. Signing is a future binary-release gate. |
| Publication | Requires an explicit separate owner decision and fresh release audit. Do not publish production/private history, data, secrets or operational records. |

Public launch requires operator-approved privacy/terms, external mail delivery, an approved public TLS/network profile, resolution of applicable runtime vulnerabilities and a separate production plan. The currently running closed beta is not touched by this work.
