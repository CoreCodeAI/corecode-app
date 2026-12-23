# Agent Note: Sign the Creation Studio in with a console session

Status: implemented

## Problem

The studio is another origin, so it cannot read the console's session. A customer who
opened it directly had to create an API key in the console and paste it. A key that was
later deleted, disabled or expired stayed in the studio until they replaced it by hand.

## Decision

- **An authorization code with PKCE.** The studio sends the visitor to
  `/studio-sign-in?state&code_challenge`. The console page asks for a sign-in when there is
  none, calls `POST /api/user/studio/code`, and returns the browser to
  `<studio>/#code&state`. The studio calls `POST /api/studio/token` with the code and its
  verifier and receives the key. The key never appears in a URL.
- **One destination.** The server returns the origin the code may go to, from
  `CanvasStudioUrl` or CoreCode's studio when that is empty. The request cannot name one.
- **Codes reuse `auth_flows`.** A code lives two minutes and is spent before its verifier is
  checked. The session that issued it must still be active at the exchange. A personal
  access token cannot issue one.
- **One shared key.** The exchange returns the account's newest working key named 创作台 in
  the `auto` group, the key the console's own studio link uses, or creates it. The user row
  is locked, so concurrent sign-ins share one key. A disabled, expired or used-up key is
  left alone and replaced by a new one, so signing in again repairs a dead key.
- **No consent screen.** Only the site's own studio can receive the code.
- **Stable failure codes.** `STUDIO_CODE_INVALID`, `STUDIO_KEY_LIMIT` and
  `STUDIO_SIGN_IN_FAILED`; the studio words them in its own language.
- **`/api/status` answers other origins.** The studio reads the display currency there. Without
  the header a site priced in rubles showed the balance in US dollars.

## Alternatives considered

- **Share the session cookie across subdomains.** The studio runs user-installed plugins and
  scripts; a cookie would give them the whole console account.
- **Pass the key in the fragment, as the console link does.** It leaves the key in the
  browser's history and needs the customer to start from the console.

## Trade-offs

- The studio has no server, so the key is kept in browser storage and does not expire.
  Signing out of the console does not revoke it; the customer deletes it on the keys page.
- A spent code that is presented again is refused, but the key it produced stays valid.
  PKCE keeps the code useless to anyone else.

## Verification

`controller/studio_sign_in_test.go` covers replay, expiry, a wrong verifier, a revoked
session, a full key list and concurrent sign-ins on SQLite and PostgreSQL 18; MySQL was not
run. A browser completed the flow against a local server and a studio on another origin.
