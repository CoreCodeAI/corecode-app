# Agent Note: Plot customer balances beside daily receipts

Status: implemented

## Problem

The finance summary reads live positive customer balances. Past daily receipts and consumption cannot establish how much each customer held.

## Decision

The insights task stores one aggregate per UTC hour. A primary key keeps the first observation when two release workers overlap. Each daily bar uses the last observation within the selected range and local day. The right axis keeps the revenue scale independent. A missing observation leaves a gap. Zero is a measured value.

## Alternatives considered

A fixed midnight snapshot would put the cutoff at the wrong time for viewers in other time zones. Replaying payments would omit gifts and quota adjustments.

## Verification

TestDailyBalanceSnapshots covers local midnight, repeated sampling, debt, staff exclusions and missing days. The finance tab test checks the plotted segments and accessible amounts.
