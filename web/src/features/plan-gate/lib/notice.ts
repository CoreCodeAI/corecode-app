/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
/**
 * CoreCode fork: reading the newcomer plan limit's mark on a log of the time it
 * ran (until 2026-12-02).
 */
import type { PlanGateKind } from '../types'

const KINDS: readonly PlanGateKind[] = ['wallet', 'other_plan', 'refused']

/** The outcome a log's `other.limited_plan_gate` names; unknown values read as none. */
export function planGateKindOf(
  other: { limited_plan_gate?: unknown } | null | undefined
): PlanGateKind | null {
  const value = other?.limited_plan_gate
  return KINDS.find((kind) => kind === value) ?? null
}
