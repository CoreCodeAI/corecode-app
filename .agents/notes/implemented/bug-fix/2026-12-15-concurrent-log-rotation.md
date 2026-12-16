# Agent Note: Serialize rotation requests from concurrent log writers

Status: implemented

## Problem

Independent polling workers incremented a shared integer and tested a shared boolean without synchronization. A polling test also read a live task during a GORM update.

## Decision

Count writes atomically and claim the rotation callback with a compare-and-swap. The scheduled callback releases that claim. Capture the test’s expected task IDs before starting its worker.

## Alternatives considered

Locking the entire logging path would serialize formatting and writes. The existing file swap lock already protects writer replacement.

## Consequences

The trigger remains approximate at the rotation boundary. Only one scheduled rotation owns the flag. Direct SetupLogger calls continue to use the file setup mutex.

## Verification

Reproduced both races during concurrent video polling. Ran the video polling tests five times under the race detector and ran the logger package under the race detector.
