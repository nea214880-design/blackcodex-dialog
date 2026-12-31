# AUTH RC source review — 2026-12-30

Scope: a new export of the DIALOG 0.8 source tree, not the existing deployed service, a native installer, or a public server release. All data used for testing was synthetic. Distribution of this snapshot does not constitute endorsement of the referenced external container or desktop runtime versions.

## Findings and checks

- Fixed a login admission-control path that returned an empty HTTP 200 on local rate-limit rejection. It now returns HTTP 429 with JSON and `Retry-After`, without issuing a session. This was an incorrect error response, not an observed authentication bypass.
- Short Go suite, race detector and vet passed. PostgreSQL 16.16 + HTTPS and local simulated mail integration passed, including upgrade from schema 007 to 008, token expiry and one-time consumption, registration cap, session revocation, preservation of existing accounts and test data and PG-only snapshot restoration. No real mail delivery, Windows runtime or media acceptance is implied.
- The 101 exact app dependency/runtime version queries against [OSV](https://osv.dev/) returned zero matches, and the linked Go application scan against the [Go vulnerability database](https://vuln.go.dev/) returned no findings. The extended Go module graph contains `golang.org/x/net` findings [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) and [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052), but the affected package is not imported or linked in the tested application. Do not infer that every referenced upstream version is free of vulnerabilities.
- The optional Windows packaging recipe now rejects the old NSIS compiler/stub pair and uses hash-pinned NSIS 3.13-1, following [CVE-2026-42171](https://security-tracker.debian.org/tracker/CVE-2026-42171). Packaging was tested privately; Windows distribution remains blocked. [Electron 45.8.3](https://releases.electronjs.org/release/v45.8.3) has newer Chromium security fixes than the pinned private 45.8.2 reference; changing it requires corresponding-source and native checks.
- The original app's AGPL-3.0-only grant is recorded separately from all third-party terms. Source SBOM is CycloneDX 1.6, regenerated deterministically; separately identified upstream runtime inventory describes only the original pinned digests. See [compliance](../compliance/COMPLIANCE.md). The root SBOM describes source inputs, not a fully enumerated runtime binary or hosted toolchain.
- The source export contains no private Git history, private configuration, credentials, database or executable releases. Its SHA256SUMS.txt identifies every included file other than the manifest itself. Source archive delivery is not public publication.

## Release limits

- No public distribution of native executables, installers, server binaries or images. These need independent release and security gates. The external runtime OCI findings remain unresolved. The isolated local self-host instructions are not permission or assurance for an Internet-facing installation.
- Signing eligibility, LGPL binary replacement and decoding, real SMTP delivery and production migration are separate outstanding tasks. See [release gates](RELEASE-GATES.md).

## Build-tool advisories and containment

The Node 24.24.0 toolchain bundles npm 11.21.3. An additional scan of 144 exact versions in its CLI graph found 40 advisories, including 23 High and no Critical: 22 High in node-tar 7.5.22 and one in promzard (the unused `npm init` path). These are not DIALOG runtime dependencies. The latest npm 12.2.3 still contains the affected tar; substituting tar 8.2.3 was incompatible with npm's extraction API and was not adopted. This is **not** an upstream npm security fix. See [node-tar advisories](https://github.com/isaacs/node-tar/security/advisories) and [OSV](https://osv.dev/).

Automatic PR builds are disabled. The manual workflow is restricted to the reviewed default branch and does not upload executables. The locked installation recipe checks the exact package.json/lock pairs, registry origin, SHA-512 SRI and the reviewed archive profile, copies verified inputs into a fresh private cache, then invokes offline npm ci with lifecycle scripts disabled. Changed manifests/locks and missing offline input fail closed. This mitigates exposure for the reviewed, immutable source snapshot, **not** arbitrary npm input or untrusted code. Reassess and update the toolchain before enabling general PR CI or accepting dependency changes. Do not execute builds from untrusted forks or author-selected refs.

Two separate clean local server builds with the guarded installation recipe on the exact same Go/Node versions produced identical runtime trees and byte-identical complete compressed archives. Both verified 24 web + 20 SDK inputs, with no npm network fetch. Full bundle SHA-256: `b64698413ec09e41ec623f68ded9c792f7f0c42ff45860f73aa4495f90787887`. Reproducibility is for this exact source and verified dependency/tool input set, not all environments. These audit binaries are not included in the source snapshot. GitHub-hosted CI was not executed.


## First 50 integration

The source-only beta.2 retains the reviewed dependency graph. This integration is limited to the approved auth-entry resend UI change and loopback SDK redirect guard (including rejection of noncanonical loopback destinations). The source localplan already includes the reviewed VPN split-default route fix. Docker containerd image-identity adapters and actual hardened image payloads are confined to private QA and are not in this public source tree. No provider credentials, actual recipient, production infrastructure, private QA procedure, database or generated binary is included.

The owner completed a separately consented, isolated real-mail test: one confirmation, one password-reset message, a successful verification and password change, failure of the old password and successful login with the new one. Registration was closed and that test slot was stopped. This does not certify a production deployment, open public registration, Windows, external media, or unrestricted provider capacity. Source-only dependency acceptance and binary/runtime gates remain distinct.


## First 50 beta.3 scoped changes

The beta.3 revision keeps the existing dependency graph, authentication/database, backend and media paths. It removes only the Raven grid emoji overlays, hides Windows distribution until a valid approved manifest exists, identifies the current 0.8 desktop protocol, updates desktop release metadata, and permits the two exact verified Node paths in the aggregate-only monitor. The Windows packaging recipe now validates and omits the app-local proprietary D3D compiler SDK DLL. Its replacement by the supported Windows system library requires native validation. No binary distribution, production migration, live traffic or native acceptance is implied by these source changes.
