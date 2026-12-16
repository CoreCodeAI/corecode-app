# Agent Note: Rotate bounded pages of unfinished tasks across polling runs

Status: implemented

## Problem

The scheduler repeatedly selected the oldest unfinished IDs. If they filled the query limit, a later video or music task could miss every poll until enough earlier tasks finished.

## Decision

On a full first page, read the highest task ID and store the boundary and last selected ID in the existing successful system task result. Resume from that result on any runner. A partial page or the boundary ends the pass. If the tail finished between runs, restart immediately. Treat failed page reads and cancellation as a failed run so the next runner resumes from the preceding success.

## Alternatives considered

An in-memory cursor resets at process handoff. An unbounded increasing cursor can starve older jobs when arrivals keep filling pages. A larger query limit increases the potential upstream burst.

## Consequences

Each scheduled poll reads the newest successful result. A full first page adds a primary key lookup. Newer arrivals beyond the boundary join the next pass. Slow channels still set the duration of a pass. The existing per-run limit, dispatch rules and settlement paths apply. Old result formats restart at the first page.

## Verification

The database matrix on SQLite, MySQL and PostgreSQL exercises continued arrivals, failed and running rows, legacy and malformed results, a disappearing tail and cancellation. Model, service and controller packages passed, including three race runs of polling and system task tests.
