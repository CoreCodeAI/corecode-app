# Agent Note: Match the browser theme from the first paint

Status: implemented

## Problem

Dark pages started with a light theme-color until the theme switch mounted. Some layouts omit that switch.

## Decision

Set the background, color scheme and browser color with the saved or system theme in the document. Keep subsequent changes in the existing theme provider beside the root class update.

## Alternatives considered

An effect in the menu depends on the route mounting a menu after the locale loads.

## Consequences

Every route uses the same two canvas colors, including during boot. Keep the document colors aligned with corecode-brand.css.

## Verification

Exercise saved overrides and system preferences. Hold locale downloads in Chromium and check the initial root and meta colors, then change the OS theme after mount.
