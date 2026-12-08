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

import { SELF_HOSTED_CLAUDE_GROUP, groupMark, leadGroups } from '../group-mark'

describe('groupMark', () => {
  it('marks the self-hosted Claude pool as full strength, and no other group', () => {
    expect(groupMark(SELF_HOSTED_CLAUDE_GROUP)).toBe('full')
    expect(groupMark(` ${SELF_HOSTED_CLAUDE_GROUP} `)).toBe('full')
    expect(groupMark('渠道满血Claude （仅限CC）')).toBeUndefined()
    expect(groupMark('')).toBeUndefined()
    expect(groupMark(null)).toBeUndefined()
  })
})

describe('leadGroups', () => {
  it('lists auto, then the self-hosted pool, then the rest in their order', () => {
    expect(
      leadGroups(
        ['GPT', SELF_HOSTED_CLAUDE_GROUP, '渠道满血Claude(可外接)', 'auto'],
        (g) => g
      )
    ).toEqual([
      'auto',
      SELF_HOSTED_CLAUDE_GROUP,
      'GPT',
      '渠道满血Claude(可外接)',
    ])
  })

  it('returns the order unchanged when no leading group is listed', () => {
    expect(leadGroups(['b', 'a'], (g) => g)).toEqual(['b', 'a'])
  })
})
