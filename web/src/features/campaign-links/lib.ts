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
import type { CampaignLink } from './types'

type LinkTags = Pick<
  CampaignLink,
  'source' | 'medium' | 'campaign' | 'content' | 'term'
>

/** The link's utm tags in the order the server's redirect writes them, the empty ones left out. */
export function utmPairs(link: LinkTags): [string, string][] {
  const pairs: [string, string][] = [
    ['utm_source', link.source],
    ['utm_medium', link.medium],
    ['utm_campaign', link.campaign],
    ['utm_content', link.content],
    ['utm_term', link.term],
  ]
  return pairs.filter(([, value]) => value !== '')
}

/** /c/<slug> on this site: what to post or print. */
export function shortLink(origin: string, slug: string): string {
  return `${origin}/c/${slug}`
}

/**
 * The landing page with the same tags spelled out, for a place that will not
 * follow a redirect. It counts toward the same link: links match sign-ups by
 * their tags, not their slug.
 */
export function fullLink(
  origin: string,
  link: LinkTags & Pick<CampaignLink, 'target_path'>
): string {
  const query = new URLSearchParams(utmPairs(link)).toString()
  return query
    ? `${origin}${link.target_path}?${query}`
    : `${origin}${link.target_path}`
}

const SLUG_LIMIT = 40

/** A short name from the source and campaign: lowercase, hyphens, at most 40 characters. */
export function suggestSlug(source: string, campaign: string): string {
  const slug = [source, campaign]
    .filter(Boolean)
    .join('-')
    .toLowerCase()
    .replaceAll(/[^a-z0-9]+/g, '-')
    .replace(/^-+/, '')
    .slice(0, SLUG_LIMIT)
    .replace(/-+$/, '')
  return slug
}

/** A campaign name typed freely, as the server accepts it: snake_case. */
export function normalizeCampaign(value: string): string {
  return value
    .toLowerCase()
    .replaceAll(/[^a-z0-9_]+/g, '_')
    .replaceAll(/_+/g, '_')
}

/** The file name a downloaded QR code is saved under. */
export function qrFileName(slug: string): string {
  return `corecode-${slug}-qr.png`
}

const SLUG_PATTERN = /^[a-z0-9][a-z0-9-]{0,39}$/
const TAG_PATTERN = /^[a-z0-9_]{1,100}$/
const CONTENT_PATTERN = /^[a-z0-9_]{0,100}$/
// The server refuses the same: an email, a wallet address, a key or a token,
// or a run of digits as long as a phone number (model/campaign_link.go).
const SECRET_PATTERN =
  /@|0x[0-9a-f]{40}|sk-|eyj[a-z0-9_-]{10,}|[0-9]{11,}|[0-9a-f]{24,}/
// eslint-disable-next-line no-control-regex
const CONTROL_PATTERN = /[\u0000-\u001f\u007f]/

/** The keyword as the server stores it: lowercase, single spaces, trimmed. */
export function normalizeTerm(value: string): string {
  return value.toLowerCase().split(/\s+/).filter(Boolean).join(' ')
}

type LinkDraft = Pick<
  CampaignLink,
  | 'slug'
  | 'source'
  | 'medium'
  | 'campaign'
  | 'content'
  | 'term'
  | 'target_path'
  | 'note'
>

/**
 * The first reason the server would refuse the draft, as the message it would
 * send, or null. Links already made, archived ones included, reserve their
 * short name and their tags.
 */
export function linkDraftProblem(
  draft: LinkDraft,
  vocabulary: {
    sources: { value: string }[]
    media: { value: string }[]
    target_paths: string[]
    links: CampaignLink[]
  }
): string | null {
  const term = normalizeTerm(draft.term)
  if (!SLUG_PATTERN.test(draft.slug)) {
    return 'The short name must be 1 to 40 lowercase letters, digits or hyphens, starting with a letter or digit'
  }
  if (!vocabulary.sources.some((entry) => entry.value === draft.source)) {
    return 'Choose a source from the list'
  }
  if (!vocabulary.media.some((entry) => entry.value === draft.medium)) {
    return 'Choose a medium from the list'
  }
  if (!TAG_PATTERN.test(draft.campaign)) {
    return 'The campaign must be 1 to 100 lowercase letters, digits or underscores'
  }
  if (!CONTENT_PATTERN.test(draft.content)) {
    return 'The placement must be up to 100 lowercase letters, digits or underscores'
  }
  if ([...term].length > 100 || CONTROL_PATTERN.test(draft.term)) {
    return 'The keyword must be lowercase, trimmed and at most 100 characters'
  }
  if (!vocabulary.target_paths.includes(draft.target_path)) {
    return 'Choose a landing page from the list'
  }
  if ([...draft.note.trim()].length > 200) {
    return 'The note must be at most 200 characters'
  }
  if (
    [draft.slug, draft.campaign, draft.content, term].some((tag) =>
      SECRET_PATTERN.test(tag)
    )
  ) {
    return 'A link must not carry an email, an account id, an address or a key'
  }
  if (vocabulary.links.some((link) => link.slug === draft.slug)) {
    return 'Another link already uses this short name'
  }
  if (
    vocabulary.links.some(
      (link) =>
        link.source === draft.source &&
        link.medium === draft.medium &&
        link.campaign === draft.campaign &&
        link.content === draft.content &&
        link.term === term
    )
  ) {
    return 'Another link already carries these tags'
  }
  return null
}
