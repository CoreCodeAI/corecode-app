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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { handleServerError } from '@/lib/handle-server-error'

import { CAMPAIGN_LINKS_KEY, createCampaignLink } from '../api'
import { linkDraftProblem, normalizeCampaign, suggestSlug } from '../lib'
import type {
  CampaignLink,
  CampaignLinkInput,
  CampaignLinksPage,
} from '../types'

const EMPTY: CampaignLinkInput = {
  slug: '',
  source: '',
  medium: '',
  campaign: '',
  content: '',
  term: '',
  target_path: '/',
  note: '',
}

/** The form that makes a promotion link from the server's vocabulary. */
export function LinkGenerator(props: {
  page: CampaignLinksPage
  onCreated: (link: CampaignLink) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [input, setInput] = useState<CampaignLinkInput>(EMPTY)
  // The short name follows the source and campaign until edited by hand.
  const [slugEdited, setSlugEdited] = useState(false)
  const slug = slugEdited
    ? input.slug
    : suggestSlug(input.source, input.campaign)

  const set = (patch: Partial<CampaignLinkInput>) =>
    setInput((previous) => ({ ...previous, ...patch }))

  const create = useMutation({
    mutationFn: () => createCampaignLink({ ...input, slug }),
    onSuccess: async (link) => {
      toast.success(t('Promotion link created'))
      props.onCreated(link)
      setInput((previous) => ({ ...EMPTY, target_path: previous.target_path }))
      setSlugEdited(false)
      await queryClient.invalidateQueries({ queryKey: CAMPAIGN_LINKS_KEY })
    },
    onError: (error) =>
      handleServerError(error, t('Failed to create the link')),
  })

  const draft = { ...input, slug }
  const problem = linkDraftProblem(draft, props.page)
  // Say what is wrong only once the form has been started.
  const started = Boolean(input.source || input.campaign || input.content)

  return (
    <form
      className='grid gap-4 sm:grid-cols-2'
      onSubmit={(event) => {
        event.preventDefault()
        if (!problem) create.mutate()
      }}
    >
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-source'>{t('Source')}</Label>
        <NativeSelect
          id='campaign-link-source'
          className='w-full'
          value={input.source}
          onChange={(event) => {
            const source = props.page.sources.find(
              (entry) => entry.value === event.target.value
            )
            set({
              source: event.target.value,
              medium: source?.default_medium ?? input.medium,
            })
          }}
        >
          <NativeSelectOption value=''>
            {t('Choose a platform')}
          </NativeSelectOption>
          {props.page.sources.map((entry) => (
            <NativeSelectOption key={entry.value} value={entry.value}>
              {entry.label} ({entry.value})
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-medium'>{t('Channel type')}</Label>
        <NativeSelect
          id='campaign-link-medium'
          className='w-full'
          value={input.medium}
          onChange={(event) => set({ medium: event.target.value })}
        >
          <NativeSelectOption value=''>
            {t('Choose a medium')}
          </NativeSelectOption>
          {props.page.media.map((entry) => (
            <NativeSelectOption key={entry.value} value={entry.value}>
              {entry.label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-campaign'>{t('Campaign')}</Label>
        <Input
          id='campaign-link-campaign'
          list='campaign-link-campaigns'
          placeholder='launch_202612'
          value={input.campaign}
          onChange={(event) =>
            set({ campaign: normalizeCampaign(event.target.value) })
          }
        />
        <datalist id='campaign-link-campaigns'>
          {props.page.campaigns.map((campaign) => (
            <option key={campaign} value={campaign} />
          ))}
        </datalist>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Use one campaign name across platforms; the source tells them apart. Lowercase letters, digits and underscores.'
          )}
        </p>
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-target'>{t('Landing page')}</Label>
        <NativeSelect
          id='campaign-link-target'
          className='w-full'
          value={input.target_path}
          onChange={(event) => set({ target_path: event.target.value })}
        >
          {props.page.target_paths.map((path) => (
            <NativeSelectOption key={path} value={path}>
              {path}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-content'>
          {t('Placement (optional)')}
        </Label>
        <Input
          id='campaign-link-content'
          placeholder='pinned_post'
          value={input.content}
          onChange={(event) =>
            set({ content: normalizeCampaign(event.target.value) })
          }
        />
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-term'>
          {t('Search keyword (optional)')}
        </Label>
        <Input
          id='campaign-link-term'
          value={input.term}
          onChange={(event) => set({ term: event.target.value })}
        />
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-slug'>{t('Short name')}</Label>
        <Input
          id='campaign-link-slug'
          className='font-mono'
          value={slug}
          maxLength={40}
          onChange={(event) => {
            setSlugEdited(true)
            set({ slug: event.target.value.toLowerCase() })
          }}
        />
        <p className='text-muted-foreground text-xs'>
          {t('The link reads /c/{{slug}}. It cannot be changed once created.', {
            slug: slug || '…',
          })}
        </p>
      </div>
      <div className='flex flex-col gap-2'>
        <Label htmlFor='campaign-link-note'>{t('Note (optional)')}</Label>
        <Input
          id='campaign-link-note'
          maxLength={200}
          value={input.note}
          onChange={(event) => set({ note: event.target.value })}
        />
      </div>
      <div className='flex items-center gap-3 sm:col-span-2'>
        <Button type='submit' disabled={problem !== null || create.isPending}>
          {t('Create link')}
        </Button>
        {started && problem ? (
          <p className='text-destructive text-xs'>{t(problem)}</p>
        ) : (
          <p className='text-muted-foreground text-xs'>
            {t(
              'Never put an email, an account id, an address or a key in a link.'
            )}
          </p>
        )}
      </div>
    </form>
  )
}
