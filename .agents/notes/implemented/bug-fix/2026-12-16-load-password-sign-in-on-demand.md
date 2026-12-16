# Agent Note: Load password sign-in on demand

Status: implemented

## Problem

The email link form loaded the alternate password, passkey and WeChat controls before a visitor chose them. Sign-in had 1,414 bytes left in its first-load budget.

## Decision

Load the second form when it renders. Show a localized loading status inside the existing terms gate. Keep the email form and the switch in the route chunk.

## Alternatives considered

Increasing the limit would keep the same download. Splitting the default email form would add a round trip to the common path.

## Consequences

Password-first installations load the additional chunk immediately. The shared chunk layout also changes on authenticated routes, so this change follows the settings locale split.

## Verification

Build the web app and run `first-load:check`. Exercise the switch and the password-only configuration in `oauth-entry.test.tsx`.
