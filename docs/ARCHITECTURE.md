# Architecture
Go monolith serves API, session/auth, messages, file authorization, call lifecycle, WebSocket refresh and static React assets. PostgreSQL holds relational application state; attachments are private filesystem blobs. The Node LiveKit bridge handles authorized SFU control; official LiveKit handles media. Electron is the Windows desktop shell and loads only its configured trusted origin. No new component is added in 0.8.

Local Compose:
```text
Browser / Electron -> HTTPS loopback Caddy -> Go (shared edge loopback)
                                     |-> Node/LiveKit (loopback)
Go -> PostgreSQL (internal private network)
Go -> private blobs (persistent bind)
Browser -> loopback UDP media (when enabled)
```
Only edge publishes loopback ports. PostgreSQL is not public; the application role is non-superuser. Separate slot, runtime manifest, generated secrets and persistent volume. Registration closed by default. Backup includes database and blobs with manifest; restore into distinct slot rotates credentials/excludes old sessions. Take a consistent backup while writers are stopped; never prune unrelated projects. For WAN operation, DNS/TLS/UDP/TURN/reverse proxy and external isolation need their own validated deployment configuration. Do not simply widen bindings. No E2EE.

## AUTH RC extension

The same Go monolith stores pending registrations and hashed one-time email tokens in PostgreSQL; no separate public service, queue infrastructure or media component is introduced. Only a configured SMTP transport can deliver verification/recovery messages. Default local deployment is closed with delivery disabled. SMTP secrets are supplied via protected files outside the source tree; use verified TLS and strict configured canonical HTTPS origins. Before public registration, approve the operator's mail infrastructure and privacy/terms, run real delivery and migration acceptance, then perform a separate public security review. Neither the isolated stand nor its CA is intended for Internet deployment.

A previous account's unverified email is not silently marked verified. Legacy and operator-created accounts continue to authenticate and change passwords in an authorized session; anonymous recovery is restricted to actually verified addresses. Public migration needs an approved safe legacy-address verification plan.
