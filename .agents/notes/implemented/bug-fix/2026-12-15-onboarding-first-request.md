# Agent Note: Verify the wizard’s selected key against recent usage

Status: implemented

## Problem

A request made under another key could complete onboarding. The account counter could also lag behind the request.

## Decision

Pass the selected ID and name to the wait step. Filter personal usage by consumption, name and wizard start time. Subtract the elapsed time since opening the wizard from the first valid HTTP Date. Apply this cutoff to the response and subsequent queries. Check the returned key ID and exclude fee-only records, task adjustments and known interrupted streams. Disable advancement while no key is selected.

## Alternatives considered

Checking last access would include requests that failed. A new endpoint would duplicate the existing user log scope.

## Consequences

The first query uses the browser clock. A fast clock can delay confirmation until the next poll. Missing or invalid Date headers leave the browser cutoff in effect. Second-resolution timestamps cannot distinguish requests in the same second. The latest page must contain a successful request under the selected name. Polling stops after ten minutes.

## Verification

The onboarding tests cover clocks a minute ahead and behind, missing Date headers, new-key selection, same-name traffic under another ID, older rows, interrupted streams, fees, successful usage and unmount.
