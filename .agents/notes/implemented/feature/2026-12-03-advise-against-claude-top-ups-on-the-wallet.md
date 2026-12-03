# Agent Note: Advise against topping up for Claude on the wallet

Status: implemented.

## Problem

Claude accounts are being banned heavily enough that the pool cannot take new
Claude usage. A customer who tops up in order to use Claude spends money the
pool cannot serve. Other models are unaffected, and the balance is shared, so
closing the wallet would refuse customers the pool can still serve.

## Decision

The wallet page opens with `ClaudeSupplyNotice`, above the balance. It tells
anyone using Claude to hold off on topping up, and says the other models are
working as usual. Payment stays available.

The copy is console locale text, not the header bell. `brand-newapi.sh` writes
`branding/notice.md` into the bell and `branding/console.json` into the
overview. Neither is the page where the top-up decision happens, and a value
written straight to new-api is replaced on the next sync.

Remove the component, and the strings only it names, when the pool can take
new Claude usage again.

## Alternatives considered

- A bell notice or an overview announcement. Both are the surfaces the sync
  owns, and a customer can top up without opening either.
- Disabling top-up. The balance pays for every model, and the other models are
  working.

## Consequences

- This is a console release. The server is unchanged.
- The five new strings are in the `rest` locale part. `Other models` was
  already in `core` and stays there.
- The notice cannot be dismissed, so it is still there when the customer
  reaches the amount field.

## Verification

- `bun run typecheck` failed on a planted `const x: number = 'a'` (`TS2322`),
  then passed: no type errors in 2,077 files.
- `bun run lint:check` reported no new findings. `oxlint` on the notice, its
  test and `wallet/index.tsx` reported 3 files and 0 diagnostics.
- `bun run test` on the notice test and `locales.test.ts`: 2 files, 7 tests
  passed.
- Built this branch and `origin/main` (`15de8f9e0`). First-load room, branch
  minus main: sign-in 1011 vs 1024, overview 128 vs 141, keys 839 vs 852.
  The entry differs by module ids only, and the stylesheet is unchanged. The
  new strings are in the `rest` locale chunks. Main's CI left the overview
  166 bytes; this change costs 13.
- A preview using the built stylesheet, in light and dark, at 1200 px and at
  390 px (`innerWidth` 390). Title, body and both status lines are at least
  4.5:1 in both themes. The two status lines stack at 390 px and do not
  overflow. The signed-in wallet was not opened.
