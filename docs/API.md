# API guide

API source of truth: backend/main.go route registration and backend/API-RU.md (detailed historical/current contracts; later version notes supersede earlier ones). AUTH RC adds email verification and password recovery; other endpoints retain the prior contract. JSON uses same-origin authenticated requests with a session cookie; mutating requests require configured Origin and allowed methods/content type. Use HTTPS at the edge; do not send passwords in query parameters or logs. WebSocket is an authorized refresh signal; fetch current state via API after notification.

Basic endpoints: GET /api/health (health); GET /api/me (session, 401 before login); POST /api/login; POST /api/logout; POST /api/register (403 by default); GET /api/contacts; GET/POST /api/messages/{peerID}; GET/POST /api/groups/{id}/messages; GET /api/files/{key} (authorization checked); GET/POST /api/calls and POST /api/calls/{id}/{join|decline|leave|token|heartbeat}. See backend/API-RU.md for request bodies, error statuses, attachments, reaction and group details. API version is not a promise of third-party compatibility.

## AUTH RC (isolated candidate)

The new self-service signup does not authenticate the caller. Existing migrated accounts retain access. The following actions use JSON, exact configured Origin, bounded requests and HTTPS. A successful verification does not create a session; sign in using the original password.

| Method | Input | Success |
|---|---|---|
| POST /api/register | `email`, `username`, `name`, `password` | 202, generic `{"ok":true}` |
| POST /api/auth/resend | `email` | 202, generic |
| POST /api/auth/verify | `token`, original `password` | 200 |
| POST /api/auth/forgot | `email` | 202, generic |
| POST /api/auth/reset | `token`, new `password` | 200 |

Invalid, consumed or expired links must be refused; pending registrations cannot log in. Registration is closed by default and is managed by the operator. New self-service accounts require email confirmation. Password reset revokes previous sessions, including outstanding reset links. A generic accepted request is not proof of an account's existence or of email delivery. No passwords or tokens belong in logs, URL queries or diagnostics. Links are generated from configured canonical application origins, never from the incoming host header; the UI presents a form from the URL fragment and consumes the token only on explicit submit.

Automatic tests use a local controlled SMTP sink. Real mail delivery, public registration, and production deployment require separate operator approval.

Migration safety: existing legacy/operator-provisioned accounts retain login and authenticated password change, but their historically unverified email addresses are not silently trusted for anonymous recovery. The recovery endpoint returns the same generic 202 for them; a token is issued only for a verified email. A safe existing-account email verification procedure is required before enabling recovery for such production accounts.

A pending signup reserves its email and username for up to two hours; the email verification link expires after 30 minutes and the reset link after 15 minutes. A legitimate applicant whose address has already been reserved may need to wait for expiry; knowledge of the email token alone cannot activate an attacker's chosen password. Mail requests consume a durable rolling 24-hour global attempt budget (default 50, including failed attempts); budget exhaustion must not invalidate an existing valid token. An email cannot be recalled after SMTP has begun; close registration to stop admission, and in-flight verification is checked against the policy before commit.
