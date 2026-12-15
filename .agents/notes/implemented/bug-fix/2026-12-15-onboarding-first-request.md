# Agent Note: Verify the wizard’s selected key against recent usage

Status: implemented

## Problem

A request made under another key could complete onboarding. The account counter could also lag behind the request.

## Decision

Pass the selected ID and name to the wait step. Filter the existing personal usage endpoint by consumption, name and wizard start time. Check the returned key ID and exclude fee-only records, task adjustments and known interrupted streams. Disable advancement while no key is selected.

## Alternatives considered

Checking last access would include requests that failed. A new endpoint would duplicate the existing user log scope.

## Consequences

The latest page of matching records must contain a successful request. Missing logs, clock skew, key renames or high traffic under duplicate names can delay confirmation. The poll retains its ten-minute limit.

## Verification

Ran the onboarding tests, type check and lint baseline. Exercised new-key selection through the wizard, same-name traffic with a different ID, older rows, an interrupted stream, a fee, successful usage and unmount.
