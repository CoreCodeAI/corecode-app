# Agent Note: Isolate model list tests from exchange rate refreshes

Status: implemented

## Problem

The ordering and group visibility tests called the pricing endpoint with an empty display quote. The background exchange rate fetch raced the next test resetting its cache. The visibility test passed the handler to a helper, so looking only for direct calls missed it.

## Decision

Prime both representations of the cached rate in the existing test helper before either test reaches the pricing handler.

## Alternatives considered

Waiting for the public exchange rate feed makes model ordering depend on external latency.

## Consequences

The pricing refresh test still exercises a cold cache through its local server.

## Verification

Run visibility, ordering and pricing tests together with `-race`. A local counting feed received one request from the unseeded visibility test. With a local quote it should receive zero.
