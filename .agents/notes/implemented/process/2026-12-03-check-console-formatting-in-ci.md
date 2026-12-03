# Agent Note: Check the console's formatting in CI

Status: implemented

## Problem

`web/` has a format check, `bun run format:check` (oxfmt, keeping the protected license headers), but no CI job ran it. Unformatted files merged unnoticed: 11 had drifted by 2026-12-03 and were reformatted in #454.

## Decision

The `web` job in `.github/workflows/ci.yml` runs `bun run format:check` after the lint check. A pull request with unformatted console files fails `web`; `bun run format` in `web/` fixes them. The step takes about a second, so it does not lengthen the job the release waits for.

## Verification

`bun run format:check` passes on `main` after #454, and the pull request's own `web` job runs the new step.
