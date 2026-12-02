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
import { describe, expect, it } from 'vitest'

import { planGateKindOf } from '../lib/notice'

describe('the mark a log carries', () => {
  it.each(['wallet', 'other_plan', 'refused'] as const)('reads %s', (kind) => {
    expect(planGateKindOf({ limited_plan_gate: kind })).toBe(kind)
  })

  it('reads nothing from a log the limit did not touch, or a value it never writes', () => {
    expect(planGateKindOf(null)).toBeNull()
    expect(planGateKindOf({})).toBeNull()
    expect(planGateKindOf({ limited_plan_gate: '' })).toBeNull()
    expect(planGateKindOf({ limited_plan_gate: 'banana' })).toBeNull()
    expect(planGateKindOf({ limited_plan_gate: true })).toBeNull()
  })
})
