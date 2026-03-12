# Login and Auth API

This document describes all backend endpoints and runtime behavior related to login/session authentication.

## Auth Model

- Auth provider: Google OAuth 2.0 / OpenID Connect.
- Session transport: HTTP-only cookie named `session_token`.
- Session storage: Redis (`auth:session:<token>`).
- Session payload:
  - `userId` (string)
  - `username` (string)
  - `email` (string, optional)
  - `avatarUrl` (string, optional)

## Endpoints

### 1) Start Google Login

- Method: `GET`
- Path: `/auth/google`
- Auth required: No

Behavior:
- Builds Google OAuth URL with:
  - `response_type=code`
  - `scope=openid email profile`
  - `access_type=offline`
  - `prompt=consent`
- Responds with `302 Found` redirect to Google consent page.

Errors:
- `500 Internal Server Error` (text body): `google oauth not configured`
  - Trigger: missing `GOOGLE_CLIENT_ID` or `GOOGLE_REDIRECT_URL`.

### 2) Google OAuth Callback

- Method: `GET`
- Path: `/auth/google/callback`
- Auth required: No
- Query params:
  - `code` (required on success path)
  - `error` (optional from Google)

Success behavior:
1. Exchanges `code` for Google access token.
2. Fetches user info from Google userinfo endpoint.
3. Upserts local user (`sub`, `email`, `name`, `picture`).
4. Ensures starter roster.
5. Creates opaque session token and stores session in Redis with configured TTL.
6. Sets `session_token` cookie.
7. Redirects with `302 Found` to `${FRONTEND_ORIGIN}/world`.

Errors (text body):
- `500`: `auth backend not initialized`
- `400`: `google oauth error: <oauth_error>`
- `400`: `missing authorization code`
- `500`: `google oauth not configured`
- `502`: `failed to exchange code for token`
- `502`: `failed to fetch user info`
- `502`: `failed to process user info`
- `502`: `google user info missing subject`
- `502`: `failed to upsert user`
- `500`: `failed to provision starter terms`
- `500`: `failed to generate session token`
- `500`: `failed to persist session`

### 3) Get Current Authenticated User

- Method: `GET`
- Path: `/api/auth/me`
- Auth required: Yes (`session_token` cookie)

Success response (`200 application/json`):

```json
{
  "userId": "u-1",
  "username": "u1",
  "email": "u1@example.com",
  "avatarUrl": "https://example.com/avatar.png"
}
```

Failure responses:
- `401 application/json`

```json
{
  "error": "authentication required"
}
```

### 4) Logout

- Method: `POST`
- Path: `/api/auth/logout`
- Auth required: No (works with or without cookie)

Behavior:
- If `session_token` cookie exists, attempts to delete corresponding Redis session.
- Always clears `session_token` cookie.

Success response (`200 application/json`):

```json
{
  "status": "ok"
}
```

## Auth-Required Routes (Session Cookie Needed)

These routes check `RequireAuthenticatedUser(...)` and return `401 {"error":"authentication required"}` when unauthenticated:

- `GET /api/auth/me`
- `GET /api/battles/{battleId}`
- `POST /api/battles/{battleId}/actions`
- `POST /api/battles/{battleId}/select-active-term`
- `POST /api/battles/{battleId}/forfeit`
- `GET /api/inventory`
- `GET /ws/battles/{battleId}` (handshake returns JSON `401` on failure)

## Example Client Flow

1. Browser navigates to `GET /auth/google`.
2. User authenticates with Google.
3. Google redirects to `GET /auth/google/callback?code=...`.
4. Backend sets `session_token` and redirects to frontend `/world`.
5. Frontend calls `GET /api/auth/me` with credentials included.
6. Frontend calls `POST /api/auth/logout` to end session.
