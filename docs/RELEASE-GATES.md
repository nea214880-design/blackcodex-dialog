# Release gates — DIALOG v0.8.0-beta.3 (First 50)

This is the isolated First 50 candidate after the published source-only v0.8.0-beta.2 release. The earlier acceptance does not carry over automatically to changed authentication code. AGPL-3.0-only remains in effect for project-owned code; separate third-party rights remain in effect. Production deployment, public registration, real email delivery, binary publication and signing are distinct gates; staging alone does not establish them.

| Gate | Policy |
|---|---|
| Source build and targeted auth security | Require clean build, actual database migration and concurrency/replay/expiry/session tests. Acceptance evidence is supplied with this candidate. |
| Web UI | Require targeted visual and functional testing for the changed screens in both themes and mobile sizes, separately from owner approval. |
| Isolated self-hosting | Require loopback TLS and private DB; default registration closed and SMTP disabled. |
| SMTP | Local transport tests do not establish external provider eligibility, DNS alignment, deliverability or pricing. The owner approved and observed exactly two real messages (registration confirmation and password reset) on a dedicated loopback test slot; recovery and new-password login succeeded. The test slot was closed and stopped. Production DNS, sender configuration, available quota and actual deployment remain separate gates. |
| Migration/rollback | Back up database and blobs with verified hashes. Roll back to the untouched pre-migration slot or snapshot; do not silently downgrade an updated database. |
| Windows signing and distribution | UNSIGNED distribution allowed only after native functional, security and legal acceptance; earlier native relaunch was blocked by SmartScreen, FFmpeg replacement/decoding and native system D3D compiler resolution/graphics are still unverified; the current recipe verifies and omits the app-local proprietary SDK DLL. Do not weaken OS security. |
| Pinned source build only | The npm 11.21.3 bundled by Node 24.24.0 contains vulnerable node-tar 7.5.22; this is **not** a general-purpose safe npm release. Only the exact reviewed manifest/lock pairs on Linux x64 are supported: validate each SRI tarball before use, reject unsafe entry classes/paths and install offline from a new private cache with lifecycle scripts disabled. Changed package inputs fail closed. No automatic PR workflow; manual, reviewed default branch only. npm init is not used. Reassess before accepting dependency updates or running other npm commands. |
| Existing runtime security | Prior pinned-OCI Critical/High findings remain open, even when the local authentication tests succeed. No Internet-facing deployment approval. |
| Windows toolchain | Earlier NSIS 3.11 builds are not for redistribution. The source recipe now pins matched Debian NSIS 3.13-1 compiler/stubs for [CVE-2026-42171](https://security-tracker.debian.org/tracker/CVE-2026-42171). The private candidate uses Electron [45.8.3](https://releases.electronjs.org/release/v45.8.3) with matching source kits. DLL replacement/decoding and native validation are required before distribution. |
| SignPath Foundation | Eligibility and approval unconfirmed; application NOT SENT, no certificate. Absence of signing is not itself a release blocker; label unsigned packages honestly. |
| Publication | Requires an explicit separate owner decision and fresh release audit. Do not publish production/private history, data, secrets or operational records. |

Public launch requires operator-approved privacy/terms, external mail delivery, an approved public TLS/network profile, resolution of applicable runtime vulnerabilities and a separate production plan. The currently running closed beta is not touched by this work.
