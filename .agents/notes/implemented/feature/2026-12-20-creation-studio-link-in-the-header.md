# Agent Note: Link the Creation Studio from the console header

Status: implemented

## Problem

The Creation Studio at `https://canvas.corecode.live/` was reachable from the console's
sidebar only. A visitor on the public pages, or a customer reading the header, had no link to
it.

## Decision

- The header gets a 创作台 link after 控制台, controlled by a new `canvas` key in
  `HeaderNavModules` that defaults to on. The static site's header (corecode-infra
  `scripts/site-header.mjs`) carries the same link, so the home page and the console agree.
- The link is marked external: the canvas is a separate site, not a router route. Its URL is
  built from `CANVAS_ORIGIN`, the one place the canvas origin is written.
- The header-navigation settings page gets no toggle. A new settings string would land in
  the core pages' first load; an administrator who needs the link off sets `canvas: false`
  in the `HeaderNavModules` option.

## Verification

- `bunx vitest run src/hooks/__tests__/top-nav-links.test.tsx src/components/layout`: 15
  pass, 2 new (shown by default with the canvas URL, hidden when the module is off).
- `bun run typecheck`, `bun run lint:check`, `bun run format:check`, `bun run build` each
  exit 0; `bun run first-load:check` leaves 22,911 bytes on `/sign-in`, 37,538 on
  `/dashboard/overview` and 37,080 on `/keys`.
