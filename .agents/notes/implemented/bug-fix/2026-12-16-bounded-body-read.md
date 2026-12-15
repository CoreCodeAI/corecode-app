# Agent Note: Reduce buffer growth when reading large relay requests

Status: implemented

## Problem

The in-memory reader allocated 54 MB to receive a 25 MB request, before validation or token estimation.

## Decision

Read the first 64 KiB before using a size hint of up to 32 MiB. Leave space for the EOF probe. Keep the original limited reader across both reads so an inaccurate hint cannot truncate a body or extend its allowance.

## Alternatives considered

Reserving the full declared length before reading any data ties up memory for stalled uploads. Unknown lengths and larger bodies keep the standard library growth policy.

## Consequences

An upload that stalls after the prefix may still retain the reservation. The sizing bounds affect allocation only. Replay, disk storage and actual size checks use the existing paths.

## Verification

Compare BenchmarkPreChannel and exercise underestimated sizes, premature EOF, oversized data, disk and memory replay. The benchmark reports cumulative allocations per operation.
