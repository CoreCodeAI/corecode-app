# Agent Note: Disable automatic channel banning by default

Status: implemented

## Problem

An upstream balance below zero disabled the image and video channels during a balance refresh. The global automatic-disable setting controls request errors, while balance refreshes use each channel's `auto_ban` setting.

## Decision

New channels default `auto_ban` to 0 in the console and in the create API when the field is omitted. An explicit value of 1 enables automatic disabling. Existing channel settings are preserved.

## Alternatives considered

Changing only the global setting leaves balance-triggered disabling enabled. Changing the database column default would introduce a schema migration for a rule that can be applied at the create API.

## Consequences

Operators can opt a channel into automatic disabling. An exhausted upstream can remain enabled and return errors until it is replenished or disabled manually.

## Verification

The channel creation tests cover omitted and explicitly enabled values across creation modes. The channel configuration tests cover the default switch and configured indicator. The local browser reached the console but did not reach the authenticated creation form.
