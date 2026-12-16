# Agent Note: Load settings editor translations with the settings routes

Status: implemented

## Problem

The authenticated sidebar imports the settings registries for navigation. The locale loader followed their dynamic imports into editors, making overview and keys visitors download translations for settings forms.

## Decision

Keep registry literals and static dependencies in the route walk. Skip dynamic imports from the system settings section registries. Settings routes await the full locale in the root loader. A component imported elsewhere by a core route still contributes its keys to that route.

## Alternatives considered

Ignoring all dynamic imports would drop translations used by the key drawer and dashboard charts. Moving all registry keys would remove the sidebar titles.

## Consequences

The full catalog still loads on navigation or during idle time. New editors mounted directly from a core page must be reachable from that page or request the remaining translations before rendering.

## Verification

The split test checks sidebar titles, editor fields and the request policy route. Against `22b94c7f8`, 1,727 keys moved from core to rest. Local production builds reduced the cold transfer for both overview and keys by 37,690 bytes each. The file counts stayed at 37 and 48.
