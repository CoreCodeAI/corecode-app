# Agent Note: Wait for the dialog completion effect in the redirect test

Status: implemented

## Problem

The full console suite observed the completion label while the completion spy still had zero calls. React can commit the label before the passive effect that delivers the notification.

## Decision

After checking the visible label, wait for the existing exact call-count assertion with Testing Library. The assertion remains one notification for the matching channel.

## Alternatives considered

A fixed delay depends on worker scheduling. A retry of the entire suite could hide this ordering issue.

## Consequences

The test follows the two separate completion signals. The production dialog and its callback contract stay the same.

## Verification

The pre-change combined console run failed on the zero-call assertion. All eight dialog cases passed with the effect-aware assertion. The console type check, lint check, build and first-load check passed.
