# Agent Note: Seek from the preceding admin log page

Status: implemented

## Problem

The administrator log table counted the entire result and skipped all earlier rows for each page. Arriving rows could shift the next page under the reader.

## Decision

Expose next_cursor in the existing admin list when more rows exist. Send before only when a matching preceding page exists in the query cache. Order by created_at and id to keep ties stable. Fetch one extra row on continuation and report total -1 to retain the numbered page's count until the end.

## Alternatives considered

A time-only cursor loses rows in the same second. An offset prefetch alongside the cursor still runs both expensive queries.

## Consequences

A direct jump without cached context still counts rows. The original count can age as data changes. The next numbered query refreshes it. ClickHouse uses display IDs and retains its existing pagination. Old clients ignore the additional field and old servers ignore before.

## Verification

Test equal timestamps, a new arrival between pages, invalid cursors, filters and the last page on three database engines. Verify that the table skips speculative offset requests on deep admin pages. Click Next on a URL without a page size and check that the request sends the cursor when navigation writes the default size into the URL.
