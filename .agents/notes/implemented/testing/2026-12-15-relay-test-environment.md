# Agent Note: Isolate relay error fixtures from inherited proxy settings

Status: implemented

## Problem

A developer shell can set lowercase and uppercase proxy variables together. The fixture set only uppercase variables and could pick up real environment settings.

## Decision

Set both spellings for the duration of each test case with t.Setenv.

## Alternatives considered

Clearing shell settings for the whole Go test invocation hides the missing fixture setup.

## Consequences

The fixture is local to its test. The service still uses its existing runtime settings.

## Verification

The original test failed for three runs in an inherited environment and passed with a clean environment. Repeat three times with both spellings present after the fix.
