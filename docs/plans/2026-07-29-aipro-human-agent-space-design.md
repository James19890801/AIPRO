# AIPRO Human-Agent Collaboration Space Design

## Context

AIPRO is an internal-use adaptation of Multica for a trusted team. It keeps
Multica's task, agent, workspace, project, skill, automation, daemon, and
runtime capabilities while presenting a focused Chinese product identity:
**AIPRO — 人机协同空间**.

The implementation keeps the existing internal package names, API prefixes,
database table names, daemon protocol, and CLI command during the first
release. This limits regression risk and preserves upstream mergeability.
Multica attribution remains visible in the product's About/legal surface.

## Decisions

### Product identity

- User-facing product name: `AIPRO`
- Chinese descriptor: `人机协同空间`
- Primary interface language remains selectable; Chinese is the preferred
  product presentation.
- Replace product-facing Multica names and artwork in the authenticated web
  application with AIPRO assets.
- Keep internal identifiers such as `@multica/*`, `multica_token`, API paths,
  Go module paths, and the CLI name until a later compatibility release.

### Authentication

“No verification” means no email link, email OTP, SMS OTP, or third-party
identity provider is required.

- An administrator invites a person with name, email, phone number, role, and
  initial password.
- The server creates or updates the invited identity and stores only a strong
  password hash.
- The user signs in with phone number and password.
- Email remains profile and invitation metadata; it is not a login proof.
- Phone numbers are canonicalized before uniqueness checks.
- Self-signup is disabled for this internal deployment.
- Existing email-code and Google endpoints remain temporarily available behind
  a compatibility feature flag so CLI/desktop flows are not broken during the
  first release. The AIPRO web UI exposes only phone/password login.
- Login failures return one generic message so callers cannot enumerate phone
  numbers.

### Invitation flow

Workspace owner/admin submits the invite form. In one database transaction the
server:

1. validates role, phone, email, and password policy;
2. creates the user when absent, or resolves an existing user by phone/email;
3. creates the pending workspace invitation linked to that user;
4. returns the invitation without sending a verification message.

The invited user signs in with the supplied phone/password and accepts the
pending invitation from the existing invitation screen. Re-inviting an existing
identity never overwrites its password unless the administrator explicitly
selects a reset action.

### Runtime ownership and sharing

The existing runtime model already has an owner and `private`/`public`
visibility within a workspace. AIPRO preserves this behavior:

- `private`: only the runtime owner and workspace owner/admin can bind agents;
- `public`: any member of the collaboration space can bind an agent.

The first release renames this UX to “仅自己使用” and “空间成员共享”. This
satisfies immediate internal collaboration without changing daemon protocol.

A subsequent project-grant increment adds explicit project sharing:

- a runtime owner selects one or more projects;
- grants are stored separately from the runtime row;
- dispatch checks the issue's project before using a project-scoped runtime;
- revoking a grant prevents new work while allowing running tasks to finish or
  be cancelled normally.

Strict project grants will not be simulated only in the UI; they require
server-side dispatch authorization and therefore ship after the authentication
foundation.

## Data model

The initial migration adds nullable compatibility fields to `"user"`:

- `phone TEXT`
- `password_hash TEXT`
- `password_updated_at TIMESTAMPTZ`
- `auth_source TEXT NOT NULL DEFAULT 'legacy_email'`

A concurrent unique index enforces canonical non-null phone uniqueness in a
separate migration, following repository migration rules.

Invitation data gains only the fields required for display and audit. Password
hashes remain exclusively on the user record and never appear in invitation
responses, logs, analytics, or realtime events.

The later runtime increment adds `runtime_project_grant` with runtime, project,
grantor, and timestamps. Relationships and cleanup are enforced in application
transactions rather than database foreign keys, per repository policy.

## API and client flow

New endpoint:

`POST /auth/password-login`

```json
{
  "phone": "+8613812345678",
  "password": "user supplied secret"
}
```

It returns the existing `LoginResponse`, sets the existing HttpOnly/CSRF
cookies, and therefore requires no downstream session rewrite.

The member invitation endpoint accepts the additional identity fields. The
React auth store adds `loginWithPassword`; the shared login page becomes a
phone/password form while retaining the existing CLI authorization confirmation
step for authenticated sessions.

## Security and error handling

- Passwords are hashed with a memory-hard password hashing function available
  to the Go backend; no reversible password storage is permitted.
- Password and phone fields are excluded from structured logs and analytics.
- Authentication remains rate limited by source IP and normalized identifier.
- Malformed phone numbers, weak passwords, identity conflicts, and duplicate
  invitations are explicit `400`/`409` responses.
- Wrong phone/password combinations always return the same `401` response.
- The Docker self-host profile stays bound to loopback by default.

## Verification

- Backend unit and handler tests cover normalization, hashing, successful login,
  wrong credentials, duplicate identities, invitation creation, and privilege
  checks.
- API schema tests cover malformed and backward-compatible responses.
- Shared view tests cover the phone/password form and error states.
- Existing auth, invitation, runtime visibility, CLI callback, and workspace
  routing suites remain green.
- A local Docker build is used for final end-to-end verification at
  `http://localhost:3000`.

## Delivery sequence

1. Fork and branch setup.
2. AIPRO brand foundation and authenticated-shell identity.
3. Phone/password schema and backend login.
4. Invitation-driven account provisioning.
5. Web login and member-management UI.
6. Runtime sharing terminology and permission regression tests.
7. Project-scoped runtime grants.
8. Docker build, smoke tests, and push to GitHub.

