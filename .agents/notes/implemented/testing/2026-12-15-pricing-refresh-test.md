# Agent Note: Isolate model ordering from exchange rate refreshes

Status: implemented

## Problem

The model ordering test called the pricing endpoint with an empty display quote. The background exchange rate fetch raced the next test resetting its cache.

## Decision

Prime both representations of the cached rate in the existing test helper and use it in the model ordering test.

## Alternatives considered

Waiting for the public exchange rate feed makes model ordering depend on external latency.

## Consequences

The pricing refresh test still exercises a cold cache through its local server.

## Verification

Run the ordering and pricing tests together with -race. The base reported shared writes in the background fetch and reset helper. Five repetitions passed with a local quote.
