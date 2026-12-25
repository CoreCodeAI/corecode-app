# Agent Note: Badge a video group with its most discounted model

Status: implemented

Replaces the rule in [Show official prices for image and video models](2026-11-10-official-prices-for-media-models.md) that a group without a token-priced model shows no discount.

## Problem

The price board's group cards show a discount for every token group and none for ByteDance, Wan and Kling. Their rows do show what each video saves, but only after the customer picks the group. The group ratio cannot supply the figure: it is 1 for all three, and the discount sits in each model's own price.

## Decision

- **A group with no token-priced model shows the lowest share of the official price among its per-second videos**, on the card, in the phone picker and in the lone-group header. The figure is the one behind the row's "Save x%" chip: `usd × group ratio × recharge price ÷ official per second`. It appears only when `getDiscountKind` calls it a discount.
- **The wording is "From 42% of official price" (低至4.2折).** Models in one group differ widely (Seedance runs from about 4.2折 to 9折), so a bare "4.2折" would claim the price of every model. The "About x折" text beside the ratio stays with token groups, where it restates the ratio.
- **A video priced in tiers is compared on its first tier.** Kling charges by resolution and sound, and `OfficialMediaPrice` holds one `per_second` per model. The operator sets it to the official price of the tier the billing expression lists first. Every tier of a Kling model carries the same discount, so the first speaks for all. Its row still says "See pricing details".
- **Per-call videos and images do not count.** A price per call has no official price per call to compare with. No image model has an official price set.

## Alternatives considered

- **An official price per tier in `OfficialMediaPrice`.** It needs new Go validation and a second copy of the tier labels in an option, to reach the same figure while a model's tiers share one discount. Reconsider it when they do not.
- **Set each video group's ratio to its discount.** The ratio multiplies every charge, so all model prices would have to be rewritten to keep what customers pay, and one ratio still cannot express several discounts.

## Verification

`price-board-media.test.tsx` covers the best of several models, the group ratio, a tiered model, a group with only per-call, unpriced or dearer models and the lone-group header. The console was also run locally against production's `/api/pricing`: Kling 低至7.8折, Seedance视频 低至4.2折, WAN3.0 低至6.7折, with every token group's badge as before.
