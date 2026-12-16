# Agent Note: Fetch prices while the pricing locale loads

Status: implemented

## Problem

Direct visits waited for all translations before requesting the price list. Prices depend on the caller's group and the site's module access policy.

## Decision

Resolve the boot identity and module access ahead of render. For permitted visits, prefetch with the same query options as the pricing components. Defer the support build descriptor to browser idle time to keep the shared entry within its first-load budget.

## Alternatives considered

Sending an anonymous fetch from the document could return a different price than a signed-in visitor should see. Importing the pricing page in the entry would also charge every route for that code.

## Consequences

The page can reuse an in-flight or fresh result. Failed preloads leave the usual page query available. Support tooling can read build metadata after the idle import completes.

## Verification

Hold both Chinese locale chunks in Chromium. Check that allowed pricing and model routes start one request before release and protected visits and sign-in start none. Check all three route budgets.
