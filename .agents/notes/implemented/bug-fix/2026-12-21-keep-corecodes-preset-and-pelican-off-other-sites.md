# Agent Note: Keep CoreCode's Magpie preset and Pelican Test off other sites

Status: implemented

## Problem

The key setup guide assumed the site is called CoreCode. On a site named "Искра API" the Magpie
command passed the name unquoted, so the shell split it in two and the command failed. The
one-click import link always carried the id `corecode`, which replaces Magpie's CoreCode preset,
and an icon path only corecode.live serves.

Pelican Test had no sidebar switch. A site without scheduled drawings showed a page that stays
empty.

## Decision

- The Magpie command quotes a name that is not one plain shell word.
- The import link takes its id from the site name, by the slug rule Magpie applies to the
  command, and its icon from the site's logo.
- `SidebarModulesAdmin` and the personal sidebar settings gain `console.pelican`, on by default.

corecode.live's name slugs to `corecode` and its logo is the path the link already used, so its
command and link are unchanged. A saved layout without the key keeps the entry.

## Consequences

"Искра API" slugs to `api`, so its Codex key variable is `API_API_KEY`. The switch hides the
sidebar entry; the page still opens by its address.
