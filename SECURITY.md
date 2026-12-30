# Security policy — source-only beta

No supported production release. The source-only beta is for isolated development evaluation, not Internet-facing deployment. Pinned runtime dependencies have unresolved Critical/High package-level findings; binary distribution and public service are blocked pending remediation and targeted verification. See [release gates](docs/RELEASE-GATES.md).

For a suspected vulnerability, do not post exploit details, credentials, personal information, dumps, logs with secrets or real server addresses in an issue. Use the repository's private vulnerability reporting feature once enabled, or the maintainer-approved security contact. If neither route is available, wait for a private reporting channel; do not expose sensitive details publicly. Include an affected version, isolated reproduction, expected/observed behavior and impact. Do not test someone else's installation without authorization.

Maintainers should acknowledge, reproduce in isolation, coordinate fixes and disclose when a patch is available. No guaranteed response SLA is promised. Never disable TLS verification or endpoint security to reproduce an error.

Security boundaries: closed registration by default, per-session authorization, CSRF/Origin enforcement, constrained uploads; transport encryption only, not E2EE. Avoid WAN publication of the local Compose profile.

AUTH RC is an isolated successor candidate, not an expansion of the prior source-only release approval. Email verification, recovery, rate limits and authorization migrations require targeted acceptance. Operator-configured SMTP must verify TLS, use secret files outside the repository and remain disabled until explicitly configured. Report any account-enumeration, concurrency, replay, origin or session-revocation defect privately; do not include email tokens or credentials in reports.

See the [final AUTH source audit](docs/SOURCE-AUDIT.md) for precise scan, build and test boundaries.
