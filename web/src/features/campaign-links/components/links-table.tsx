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

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { CAMPAIGN_LINKS_KEY, setCampaignLinkArchived } from '../api'
import { utmPairs } from '../lib'
import type { CampaignLink } from '../types'
import { LinkResult } from './link-result'

/** Every link made so far, with its links and QR code, archived ones behind a switch. */
export function LinksTable(props: { links: CampaignLink[] }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [showArchived, setShowArchived] = useState(false)
  const [open, setOpen] = useState<CampaignLink | null>(null)
  const archivedCount = props.links.filter(
    (link) => link.archived_at > 0
  ).length
  const rows = showArchived
    ? props.links
    : props.links.filter((link) => link.archived_at === 0)

  const archive = useMutation({
    mutationFn: (link: CampaignLink) =>
      setCampaignLinkArchived(link.id, link.archived_at === 0),
    onSuccess: async (link) => {
      toast.success(
        link.archived_at > 0 ? t('Link archived') : t('Link restored')
      )
      await queryClient.invalidateQueries({ queryKey: CAMPAIGN_LINKS_KEY })
    },
    onError: (error) =>
      handleServerError(error, t('Failed to update the link')),
  })

  return (
    <div className='flex flex-col gap-3'>
      <div className='flex items-center gap-2'>
        <Switch
          id='campaign-links-archived'
          checked={showArchived}
          onCheckedChange={setShowArchived}
        />
        <Label htmlFor='campaign-links-archived'>
          {t('Show archived links ({{count}})', { count: archivedCount })}
        </Label>
      </div>
      {rows.length === 0 ? (
        <p className='text-muted-foreground text-sm'>
          {t('No promotion links yet. Create one above.')}
        </p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Short name')}</TableHead>
              <TableHead>{t('Tags')}</TableHead>
              <TableHead>{t('Landing page')}</TableHead>
              <TableHead>{t('Note')}</TableHead>
              <TableHead>{t('Created')}</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((link) => (
              <TableRow key={link.id}>
                <TableCell className='font-mono'>
                  /c/{link.slug}
                  {link.archived_at > 0 && (
                    <Badge variant='secondary' className='ml-2'>
                      {t('Archived')}
                    </Badge>
                  )}
                </TableCell>
                <TableCell>
                  <div className='flex flex-col gap-0.5 font-mono text-xs'>
                    {utmPairs(link).map(([key, value]) => (
                      <span key={key}>
                        <span className='text-muted-foreground'>
                          {key.replace('utm_', '')}=
                        </span>
                        {value}
                      </span>
                    ))}
                  </div>
                </TableCell>
                <TableCell className='font-mono'>{link.target_path}</TableCell>
                <TableCell className='max-w-60 break-words whitespace-normal'>
                  {link.note || '-'}
                </TableCell>
                <TableCell className='font-mono tabular-nums'>
                  {formatTimestampToDate(link.created_at)}
                </TableCell>
                <TableCell>
                  <div className='flex justify-end gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setOpen(link)}
                    >
                      {t('Links and QR code')}
                    </Button>
                    <Button
                      size='sm'
                      variant='ghost'
                      disabled={archive.isPending}
                      onClick={() => archive.mutate(link)}
                    >
                      {link.archived_at > 0 ? t('Restore') : t('Archive')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {open && (
        <Dialog
          open
          onOpenChange={(next) => !next && setOpen(null)}
          title={`/c/${open.slug}`}
          description={t(
            'An archived link keeps redirecting, since a printed QR code may still point at it.'
          )}
        >
          <LinkResult link={open} />
        </Dialog>
      )}
    </div>
  )
}
