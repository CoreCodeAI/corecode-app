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

import { ImageOff, Loader2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

/** Logical size the stored answers are drawn at. */
export const PELICAN_FRAME_WIDTH = 1024
export const PELICAN_FRAME_HEIGHT = 768

/**
 * A 4:3 window that scales one stored answer down to its container. The
 * answer is untrusted model output, so it always runs in a sandboxed frame
 * without `allow-same-origin` and never receives pointer input here.
 */
export function ArtworkFrame(props: {
  html?: string
  error?: boolean
  label: string
  className?: string
}) {
  const { t } = useTranslation()
  const containerRef = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)

  useEffect(() => {
    const node = containerRef.current
    if (!node) return
    setWidth(node.clientWidth)
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0]
      if (entry) {
        setWidth(entry.contentRect.width)
      }
    })
    observer.observe(node)
    return () => observer.disconnect()
  }, [])

  const scale = width > 0 ? width / PELICAN_FRAME_WIDTH : 0

  return (
    <div
      ref={containerRef}
      className={cn(
        'bg-muted relative aspect-[4/3] w-full overflow-hidden',
        props.className
      )}
    >
      {props.html === undefined ? (
        <div className='text-muted-foreground absolute inset-0 flex items-center justify-center gap-2 text-xs'>
          {props.error === true ? (
            <ImageOff className='size-4 shrink-0' aria-hidden />
          ) : (
            <Loader2 className='size-4 shrink-0 animate-spin' aria-hidden />
          )}
          <span>
            {props.error === true
              ? t('The artwork could not be loaded.')
              : t('Loading artwork…')}
          </span>
        </div>
      ) : (
        <iframe
          title={props.label}
          srcDoc={props.html}
          sandbox='allow-scripts'
          referrerPolicy='no-referrer'
          scrolling='no'
          tabIndex={-1}
          className='pointer-events-none absolute top-0 left-0 origin-top-left border-0'
          style={{
            width: PELICAN_FRAME_WIDTH,
            height: PELICAN_FRAME_HEIGHT,
            transform: `scale(${scale})`,
          }}
        />
      )}
    </div>
  )
}
