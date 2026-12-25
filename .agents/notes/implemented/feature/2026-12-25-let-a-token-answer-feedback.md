# Agent Note: Let a scoped access token answer feedback

Status: implemented

## Problem

The operator wants reports investigated automatically and answered after a person approves the draft
in Feishu. The program that sends an approved reply needs `PATCH /api/feedback/admin/:id`, which
[the feedback page](2026-10-28-console-feedback.md) reserved for a console session. Giving the program
an administrator's session would give it everything the administrator can do.

## Decision

- **A `feedback` permission for access tokens.** `feedback:read` covers the administrator's list and
  the open count, `feedback:write` covers the update. Administrators can grant both; the customer
  routes stay session-only.
- **`expected_updated_time` on the update, optional.** The draft is written minutes or hours before it
  is approved. When the field is set and the report has changed since, because the customer added
  information or someone else answered, the update is refused and nothing is granted. The console does
  not send it and behaves as before.

The reward limit stays $1000 and one reward per report. The caller applies its own lower limit.

## Alternatives considered

- **Write the reply and the credit in SQL.** It would copy the transaction, the cache update, the
  system log entry and the unread notice, and drift from them.
- **A reward limit in the token's permission.** Scopes have no parameters, and the one caller has a
  limit already.

## Consequences

A leaked `feedback:write` token can grant up to $1000 on each unrewarded report. Every use is in the
audit log with the token's reference, and the token can be revoked in the console.

## Verification

- `TestUpdateFeedbackRefusesAReplyToAnOlderVersion`: a stale update changes neither the report nor the
  balance, and one with the current time goes through.
- `go test ./router`: every dashboard route has a token rule and every scope is in the catalog.
