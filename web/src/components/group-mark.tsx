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
import { ShieldCheck } from 'lucide-react'
import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'

import { groupMark, type GroupMarkKind } from '@/lib/group-mark'
import { cn } from '@/lib/utils'

// The colors are inline so the mark adds no class to the stylesheet every
// page loads.
const MARK_STYLE: Record<GroupMarkKind, CSSProperties> = {
  full: { background: 'linear-gradient(135deg, #f97316, #dc2626)' },
}

const MARK_LABEL: Record<GroupMarkKind, string> = {
  full: '满血',
}

/** The label a marked group carries before its name; nothing otherwise. */
export function GroupMark(props: {
  group?: string | null
  className?: string
}) {
  const { t } = useTranslation()
  const kind = groupMark(props.group)
  if (!kind) return null
  return (
    <span
      data-group-mark={kind}
      style={MARK_STYLE[kind]}
      className={cn(
        'inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-0.5 text-xs leading-none font-semibold whitespace-nowrap text-white',
        props.className
      )}
    >
      <ShieldCheck aria-hidden='true' className='size-3' />
      {t(MARK_LABEL[kind])}
    </span>
  )
}
