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

import {
  fullLink,
  linkDraftProblem,
  normalizeCampaign,
  normalizeTerm,
  qrFileName,
  shortLink,
  suggestSlug,
  utmPairs,
} from '../lib'
import type { CampaignLink } from '../types'

const link: CampaignLink = {
  id: 1,
  slug: 'launch-x',
  source: 'x',
  medium: 'social',
  campaign: 'launch',
  content: '',
  term: 'claude api',
  target_path: '/en/',
  note: '',
  created_by: 1,
  created_at: 1,
  archived_at: 0,
}

describe('promotion link forms', () => {
  it('lists the tags in the order the server redirect writes them, without empty ones', () => {
    expect(utmPairs({ ...link, content: 'pinned' })).toEqual([
      ['utm_source', 'x'],
      ['utm_medium', 'social'],
      ['utm_campaign', 'launch'],
      ['utm_content', 'pinned'],
      ['utm_term', 'claude api'],
    ])
    expect(utmPairs(link).map(([key]) => key)).not.toContain('utm_content')
  })

  it('builds the short and full links on the given origin', () => {
    expect(shortLink('https://corecode.live', 'launch-x')).toBe(
      'https://corecode.live/c/launch-x'
    )
    // The same query the server's Location carries for this link.
    expect(fullLink('https://corecode.live', link)).toBe(
      'https://corecode.live/en/?utm_source=x&utm_medium=social&utm_campaign=launch&utm_term=claude+api'
    )
    expect(qrFileName('launch-x')).toBe('corecode-launch-x-qr.png')
  })
})

describe('suggestSlug', () => {
  it('joins source and campaign with hyphens', () => {
    expect(suggestSlug('linuxdo', 'launch_202612')).toBe(
      'linuxdo-launch-202612'
    )
    expect(suggestSlug('x', '')).toBe('x')
    expect(suggestSlug('', '')).toBe('')
  })

  it('stays within 40 characters and never ends on a hyphen', () => {
    const slug = suggestSlug(
      'xiaohongshu',
      'a_very_long_campaign_name_for_the_spring'
    )
    expect(slug.length).toBeLessThanOrEqual(40)
    expect(slug).toMatch(/^[a-z0-9][a-z0-9-]*[a-z0-9]$/)
  })
})

describe('normalizers', () => {
  it('turns a typed campaign into snake_case', () => {
    expect(normalizeCampaign('Spring Sale!')).toBe('spring_sale_')
    expect(normalizeCampaign('launch__x')).toBe('launch_x')
  })

  it('lowercases a keyword and collapses its spaces', () => {
    expect(normalizeTerm('  Claude   API ')).toBe('claude api')
  })
})

describe('linkDraftProblem', () => {
  const vocabulary = {
    sources: [{ value: 'x' }, { value: 'telegram' }],
    media: [{ value: 'social' }, { value: 'community' }],
    target_paths: ['/', '/en/'],
    links: [link],
  }
  const draft = {
    slug: 'launch-tg',
    source: 'telegram',
    medium: 'community',
    campaign: 'launch',
    content: '',
    term: '',
    target_path: '/',
    note: '',
  }

  it('accepts a draft the server would accept', () => {
    expect(linkDraftProblem(draft, vocabulary)).toBeNull()
  })

  it.each([
    [
      { slug: '-x' },
      'The short name must be 1 to 40 lowercase letters, digits or hyphens, starting with a letter or digit',
    ],
    [{ source: 'myspace' }, 'Choose a source from the list'],
    [{ medium: 'qr' }, 'Choose a medium from the list'],
    [
      { campaign: '' },
      'The campaign must be 1 to 100 lowercase letters, digits or underscores',
    ],
    [
      { content: 'ep.3' },
      'The placement must be up to 100 lowercase letters, digits or underscores',
    ],
    [
      { term: 'a\u0001' },
      'The keyword must be lowercase, trimmed and at most 100 characters',
    ],
    [{ target_path: '/c/x' }, 'Choose a landing page from the list'],
    [{ note: 'n'.repeat(201) }, 'The note must be at most 200 characters'],
    [
      { term: 'me@example.com' },
      'A link must not carry an email, an account id, an address or a key',
    ],
    [
      { campaign: 'call_13800138000' },
      'A link must not carry an email, an account id, an address or a key',
    ],
    [{ slug: 'launch-x' }, 'Another link already uses this short name'],
    [
      { source: 'x', medium: 'social', term: ' Claude  API ' },
      'Another link already carries these tags',
    ],
  ])('refuses %o', (patch, message) => {
    expect(linkDraftProblem({ ...draft, ...patch }, vocabulary)).toBe(message)
  })
})
