# AIPRO Human-Agent Collaboration Space Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Deliver an internal AIPRO build that preserves Multica features, presents the AIPRO brand, supports phone/password login without OTP, provisions invited users, and keeps owner-controlled runtime sharing.

**Architecture:** Keep the existing Go/Next.js/session architecture and compatibility identifiers. Add phone/password credentials at the user boundary, reuse the existing JWT/cookie login response, extend invitation provisioning transactionally, and expose existing runtime `private`/`public` authorization as personal/space sharing. Defer strict project-scoped dispatch grants until the authenticated first release is stable.

**Tech Stack:** Go 1.26, Chi, PostgreSQL 17, sqlc, Argon2id, Next.js 16, React, Zustand, Zod, Vitest, Docker Compose.

---

### Task 1: Add AIPRO brand foundation

**Files:**
- Create: `packages/core/brand/product.ts`
- Create: `packages/core/brand/index.ts`
- Modify: `packages/core/package.json`
- Modify: `apps/web/app/layout.tsx`
- Modify: `apps/web/app/(auth)/login/page.tsx`
- Modify: `apps/web/app/not-found.tsx`
- Modify: `packages/views/layout/app-sidebar.tsx`
- Test: `apps/web/app/(auth)/login/page.test.tsx`

**Step 1: Write the failing tests**

Update the login-page and metadata assertions to expect `AIPRO` and
`AIPRO — 人机协同空间`, while adding an assertion that the legal/about surface
still exposes Multica attribution.

**Step 2: Run tests to verify they fail**

Run:

```bash
pnpm --filter @multica/web test -- 'app/(auth)/login/page.test.tsx'
```

Expected: FAIL because current UI renders Multica.

**Step 3: Implement the shared product constants**

Export:

```ts
export const PRODUCT_NAME = "AIPRO";
export const PRODUCT_TAGLINE_ZH = "人机协同空间";
export const PRODUCT_FULL_NAME = `${PRODUCT_NAME} — ${PRODUCT_TAGLINE_ZH}`;
export const UPSTREAM_ATTRIBUTION = "Built from the Multica open-source project";
```

Use constants for authenticated web metadata, login heading, fallback workspace
name, loading surfaces, and not-found navigation. Do not rename package imports,
cookies, API routes, or CLI commands.

**Step 4: Run targeted tests**

Run the same Vitest command and expect PASS.

**Step 5: Commit**

```bash
git add packages/core/brand packages/core/package.json apps/web packages/views/layout
git commit -m "feat(brand): introduce AIPRO product identity"
```

### Task 2: Add phone/password user schema

**Files:**
- Create: `server/migrations/233_user_password_auth.up.sql`
- Create: `server/migrations/233_user_password_auth.down.sql`
- Create: `server/migrations/234_user_phone_unique_index.up.sql`
- Create: `server/migrations/234_user_phone_unique_index.down.sql`
- Modify: `server/pkg/db/queries/user.sql`
- Regenerate: `server/pkg/db/generated/user.sql.go`
- Regenerate: `server/pkg/db/generated/models.go`

**Step 1: Add a migration verification test**

Add handler/database assertions that a user can round-trip normalized `phone`,
`password_hash`, `password_updated_at`, and `auth_source`.

**Step 2: Run the focused backend test**

```bash
cd server && go test ./internal/handler -run 'PasswordAuthSchema' -count=1
```

Expected: FAIL because columns and queries do not exist.

**Step 3: Add reversible migrations**

Migration 233 adds nullable credentials and an `auth_source` default without
foreign keys. Migration 234 contains only:

```sql
CREATE UNIQUE INDEX CONCURRENTLY user_phone_unique
ON "user" (phone)
WHERE phone IS NOT NULL;
```

The down migration drops the index concurrently in its own file.

**Step 4: Add sqlc queries**

Add `GetUserByPhone`, `UpdateUserPasswordCredentials`, and
`CreateInvitedUser`, then run:

```bash
make sqlc
```

**Step 5: Run migration and query tests**

Run the focused Go test and expect PASS.

**Step 6: Commit**

```bash
git add server/migrations server/pkg/db
git commit -m "feat(auth): add phone password identity schema"
```

### Task 3: Implement secure password login

**Files:**
- Create: `server/internal/auth/password.go`
- Create: `server/internal/auth/password_test.go`
- Modify: `server/internal/handler/auth.go`
- Modify: `server/internal/handler/handler_test.go`
- Modify: `server/cmd/server/router.go`
- Modify: `server/go.mod`
- Modify: `server/go.sum`

**Step 1: Write failing password tests**

Cover:

- Chinese mainland and international phone normalization;
- Argon2id hash/verify;
- unique salt generation;
- correct phone/password login;
- wrong phone and wrong password returning identical `401` bodies;
- response sets existing auth/CSRF cookies;
- credential fields never appear in JSON.

**Step 2: Run tests to verify failure**

```bash
cd server && go test ./internal/auth ./internal/handler -run 'Password|Phone' -count=1
```

Expected: FAIL because helper and handler are absent.

**Step 3: Implement phone normalization and Argon2id**

Use a versioned encoded hash containing algorithm parameters, salt, and digest.
Use constant-time verification and cap accepted password/request sizes.

**Step 4: Implement `POST /auth/password-login`**

Decode:

```go
type PasswordLoginRequest struct {
    Phone    string `json:"phone"`
    Password string `json:"password"`
}
```

Resolve the user by canonical phone, verify credentials, then reuse
`issueJWT`, `auth.SetAuthCookies`, CloudFront cookies, and `LoginResponse`.
Attach the existing auth verification rate limiter.

**Step 5: Run focused tests**

Expect PASS.

**Step 6: Commit**

```bash
git add server
git commit -m "feat(auth): support phone password login"
```

### Task 4: Add typed client password authentication

**Files:**
- Modify: `packages/core/types/user.ts`
- Modify: `packages/core/api/client.ts`
- Modify: `packages/core/api/schemas.ts`
- Modify: `packages/core/api/schemas.test.ts`
- Modify: `packages/core/auth/store.ts`
- Modify: `packages/core/auth/store.test.ts`

**Step 1: Write failing API/store tests**

Assert `passwordLogin(phone, password)` posts the correct body, parses the
existing login response, persists a bearer token in token mode, and relies on
cookies in web mode.

**Step 2: Run tests**

```bash
pnpm --filter @multica/core test -- auth api
```

Expected: FAIL because the method is absent.

**Step 3: Implement the API and store methods**

Add optional `phone` to the user schema with a defensive default and implement
`loginWithPassword` following the existing `verifyCode` session path.

**Step 4: Run tests and commit**

```bash
pnpm --filter @multica/core test -- auth api
git add packages/core
git commit -m "feat(auth): add typed password login client"
```

### Task 5: Replace web OTP login with phone/password

**Files:**
- Modify: `packages/views/auth/login-page.tsx`
- Modify: `packages/views/auth/login-page.test.tsx`
- Modify: `packages/views/locales/en/auth.json`
- Modify: `packages/views/locales/zh-Hans/auth.json`
- Modify: `packages/views/locales/ja/auth.json`
- Modify: `packages/views/locales/ko/auth.json`
- Modify: `apps/web/app/(auth)/login/page.test.tsx`

**Step 1: Replace OTP tests with password-flow tests**

Test phone and password controls, submitting credentials, loading state,
generic invalid-credential state, successful workspace seeding/navigation,
and unchanged authenticated CLI callback confirmation.

**Step 2: Run tests to verify failure**

```bash
pnpm --filter @multica/views test -- login-page
pnpm --filter @multica/web test -- 'app/(auth)/login/page.test.tsx'
```

**Step 3: Implement the single-step form**

Remove OTP UI from the AIPRO web flow and call
`useAuthStore.getState().loginWithPassword`. Preserve CLI callback token
redirect after password login.

**Step 4: Update translations**

Chinese copy:

- `登录 AIPRO`
- `使用手机号和密码进入人机协同空间`
- `手机号`
- `密码`
- `手机号或密码不正确`

**Step 5: Run tests and commit**

```bash
git add packages/views apps/web
git commit -m "feat(auth): use phone password login in AIPRO web"
```

### Task 6: Provision invited users

**Files:**
- Modify: `server/internal/handler/workspace.go`
- Modify: `server/internal/handler/invitation.go`
- Modify: `server/internal/handler/invitation_test.go`
- Modify: `server/pkg/db/queries/invitation.sql`
- Regenerate: `server/pkg/db/generated/invitation.sql.go`
- Modify: `packages/core/types/api.ts`
- Modify: `packages/core/types/workspace.ts`

**Step 1: Write failing invitation tests**

Cover owner/admin authorization, new user provisioning, existing user reuse,
phone/email conflicts, weak password rejection, password non-overwrite for an
existing account, and absence of secrets in responses/events.

**Step 2: Run focused tests**

```bash
cd server && go test ./internal/handler -run 'Invitation.*Password|Provision' -count=1
```

**Step 3: Extend invitation input transactionally**

Accept:

```json
{
  "name": "Team member",
  "email": "member@example.com",
  "phone": "+8613812345678",
  "password": "initial password",
  "role": "member"
}
```

Create the invited user and invitation in one transaction. Existing users are
resolved without overwriting their password.

**Step 4: Regenerate sqlc, run tests, and commit**

```bash
make sqlc
git add server packages/core/types
git commit -m "feat(invitations): provision phone password accounts"
```

### Task 7: Extend the member invitation UI

**Files:**
- Modify: `packages/views/settings/components/members-tab.tsx`
- Modify: `packages/views/settings/components/members-tab.test.tsx`
- Modify: `packages/views/locales/en/settings.json`
- Modify: `packages/views/locales/zh-Hans/settings.json`
- Modify: `packages/views/locales/ja/settings.json`
- Modify: `packages/views/locales/ko/settings.json`

**Step 1: Write failing form tests**

Assert name/email/phone/password/role fields, password visibility control,
validation, submit payload, reset on success, and safe error rendering.

**Step 2: Run test to verify failure**

```bash
pnpm --filter @multica/views test -- members-tab
```

**Step 3: Implement the invitation form**

Use existing Input/Select/Button primitives and password-manager-compatible
autocomplete values. Never echo the password after submit.

**Step 4: Run tests and commit**

```bash
git add packages/views
git commit -m "feat(members): invite AIPRO accounts with credentials"
```

### Task 8: Present runtime ownership and space sharing

**Files:**
- Modify: `packages/views/runtimes/components/runtime-detail.tsx`
- Modify: `packages/views/runtimes/components/runtime-settings-page.tsx`
- Modify: `packages/views/runtimes/components/runtime-detail-visibility.test.tsx`
- Modify: `packages/views/locales/en/runtimes.json`
- Modify: `packages/views/locales/zh-Hans/runtimes.json`
- Verify: `server/internal/handler/runtime_visibility_test.go`

**Step 1: Add failing visibility copy and authorization tests**

Verify `private` renders as personal-only and `public` renders as collaboration
space sharing. Preserve the current server truth table for owner/admin/member.

**Step 2: Run tests**

```bash
pnpm --filter @multica/views test -- runtime-detail-visibility
cd server && go test ./internal/handler -run RuntimeVisibility -count=1
```

**Step 3: Update terminology and explanatory copy**

Do not change runtime wire values or authorization logic in this increment.

**Step 4: Run tests and commit**

```bash
git add packages/views
git commit -m "feat(runtimes): clarify personal and space sharing"
```

### Task 9: Full verification and local deployment

**Files:**
- Modify if needed: `.env.example`
- Modify if needed: `docker-compose.selfhost.yml`
- Create: `docs/AIPRO_LOCAL_SETUP.md`

**Step 1: Run format and targeted suites**

```bash
gofmt -w server/internal/auth server/internal/handler
pnpm typecheck
pnpm test
make test
```

Expected: PASS.

**Step 2: Build and start**

```bash
make selfhost-stop
make selfhost-build
curl -fsS http://localhost:8080/health
curl -fsS -o /dev/null http://localhost:3000
```

Expected: backend JSON status `ok` and frontend HTTP 200.

**Step 3: Smoke-test**

Create an owner credential, sign in with phone/password, invite a second user,
accept the invitation, switch runtime visibility, and verify agent creation
authorization.

**Step 4: Document local operation and commit**

```bash
git add docs .env.example docker-compose.selfhost.yml
git commit -m "docs: add AIPRO local operation guide"
```

### Task 10: Push the completed branch

**Step 1: Review repository state**

```bash
git status --short
git log --oneline --decorate -12
```

Expected: clean worktree with atomic AIPRO commits.

**Step 2: Push**

```bash
git push -u origin codex/aipro-transformation
```

**Step 3: Verify GitHub**

```bash
gh repo view James19890801/AIPRO --web
```

Expected: branch is visible in `James19890801/AIPRO`.

