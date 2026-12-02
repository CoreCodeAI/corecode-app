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
import { Download } from 'lucide-react'
import { QRCodeCanvas } from 'qrcode.react'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'

import { fullLink, qrFileName, shortLink } from '../lib'
import type { CampaignLink } from '../types'

function LinkLine(props: { label: string; value: string }) {
  return (
    <div className='flex min-w-0 flex-col gap-1'>
      <span className='text-muted-foreground text-xs'>{props.label}</span>
      <div className='flex min-w-0 items-center gap-2'>
        <code className='bg-muted min-w-0 flex-1 rounded-md px-3 py-2 font-mono text-sm break-all'>
          {props.value}
        </code>
        <CopyButton value={props.value} variant='outline' />
      </div>
    </div>
  )
}

/** A link's short form, full form and QR code, each ready to copy or save. */
export function LinkResult(props: { link: CampaignLink }) {
  const { t } = useTranslation()
  const canvas = useRef<HTMLCanvasElement>(null)
  const origin = window.location.origin
  const short = shortLink(origin, props.link.slug)
  const download = () => {
    const node = canvas.current
    if (!node) return
    const anchor = document.createElement('a')
    anchor.href = node.toDataURL('image/png')
    anchor.download = qrFileName(props.link.slug)
    anchor.click()
  }
  return (
    <div className='flex flex-col gap-4 sm:flex-row sm:items-start'>
      <div className='flex min-w-0 flex-1 flex-col gap-3'>
        <LinkLine label={t('Short link')} value={short} />
        <LinkLine
          label={t('Full link (same tags)')}
          value={fullLink(origin, props.link)}
        />
      </div>
      <div className='flex flex-col items-center gap-2'>
        <div className='rounded-lg bg-white p-3'>
          <QRCodeCanvas ref={canvas} value={short} size={160} marginSize={1} />
        </div>
        <Button size='sm' variant='outline' onClick={download}>
          <Download />
          {t('Download QR code')}
        </Button>
      </div>
    </div>
  )
}
