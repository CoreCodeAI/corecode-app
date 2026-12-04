# Agent Note: Remove the Claude top-up notice

Status: implemented

## Problem

The wallet opened with `ClaudeSupplyNotice`, a fork-only banner telling anyone using Claude to hold off topping up ([2026-12-03-advise-against-claude-top-ups-on-the-wallet](../feature/2026-12-03-advise-against-claude-top-ups-on-the-wallet.md)). On 2026-12-04 the owner asked for the reminder to be removed. The banner was not tied to any payment condition: a top-up still credits the shared balance whether or not it shows.

## Decision

- Remove the notice component and its test, and the import and element from `web/src/features/wallet/index.tsx`. The balance card is again the wallet's first block.
- Delete the five locale keys only the notice named, from all eight locale files: the title, its body sentence, `Claude models`, `Hold off on topping up` and `Working as usual`. `Other models` stays: the model-square order dialog and site insights name it.

## Alternatives considered

- Keep the notice and soften its copy. The owner asked for the reminder to be gone, and a shorter reminder still takes the wallet's first block.
- Leave the five keys for a future notice. A key no console source names is filed in the `core` locale part, which `/dashboard/overview` and `/keys` load on first visit, so a notice that no longer renders would still cost those pages bytes.
- Disable top-up. The balance pays for every model, and payment never depended on the notice.

## Consequences

- The wallet opens with the balance. A customer topping up for Claude no longer sees a warning there.
- The five strings and their translations leave the console. Reintroducing the advice needs new copy.
- This is a console release. The server, its options and the payment flow are unchanged.

## Verification

- `bun run typecheck`: no type errors in 2,075 files across 2 projects.
- `bun run lint:check`: no new lint findings. `bunx oxlint -c .oxlintrc.json src/features/wallet/index.tsx`: 0 warnings, 0 errors on 1 file.
- `bun run test`: 452 files, 4,747 tests passed.
- `localeParts` on this branch and on `origin/main` (`d61486072`): the five keys were `rest` on main and absent here, and no other key changed part.
- `bun run build && bun run first-load:check`: 1,010 bytes left on `/sign-in`, 127 on `/dashboard/overview`, 838 on `/keys`, 14 more than main's build on each page; the three pages' file lists match main's except the entry's content hash. The branch's `dist/` does not contain the notice text; main's `i18n-rest-zhCN` chunk did.
- `bun run format:check`: 2,114 files checked, no findings.
- `node ../corecode-infra/scripts/verify-agent-notes.mjs --component .agents/notes` reports the same 64 pre-existing findings on `origin/main` and on this branch; the new note adds none.
- Not verified: the signed-in wallet was not opened in a browser.
