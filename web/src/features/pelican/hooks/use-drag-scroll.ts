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

import { useEffect, useRef } from 'react'

/** How far a mouse press moves before it is a drag rather than a click. */
const DRAG_THRESHOLD_PX = 5

/**
 * Lets a mouse drag a sideways-scrolling element. Touch, pens and trackpads
 * already scroll it natively. A press that turned into a drag does not click
 * whatever it started on.
 */
export function useDragScroll<T extends HTMLElement>() {
  const ref = useRef<T>(null)

  useEffect(() => {
    const node = ref.current
    if (!node) return

    let pointer: number | null = null
    let startX = 0
    let startScroll = 0
    let dragged = false
    let idleCursor = ''

    // Moves and the release are followed on the window, so a drag keeps going
    // after the mouse leaves the row, without relying on pointer capture.
    const onPointerMove = (event: PointerEvent) => {
      if (event.pointerId !== pointer) return
      const dx = event.clientX - startX
      if (!dragged) {
        if (Math.abs(dx) < DRAG_THRESHOLD_PX) return
        dragged = true
        idleCursor = node.style.cursor
        node.style.cursor = 'grabbing'
      }
      node.scrollLeft = startScroll - dx
    }
    const stopFollowing = () => {
      window.removeEventListener('pointermove', onPointerMove)
      window.removeEventListener('pointerup', onPointerEnd)
      window.removeEventListener('pointercancel', onPointerEnd)
    }
    const onPointerEnd = (event: PointerEvent) => {
      if (event.pointerId !== pointer) return
      pointer = null
      stopFollowing()
      if (!dragged) return
      node.style.cursor = idleCursor
      // The click that ends a drag fires before any timer; a keyboard click
      // later must not be swallowed.
      setTimeout(() => (dragged = false))
    }
    const onPointerDown = (event: PointerEvent) => {
      if (event.pointerType !== 'mouse' || event.button !== 0) return
      pointer = event.pointerId
      startX = event.clientX
      startScroll = node.scrollLeft
      dragged = false
      window.addEventListener('pointermove', onPointerMove)
      window.addEventListener('pointerup', onPointerEnd)
      window.addEventListener('pointercancel', onPointerEnd)
    }
    const onClick = (event: MouseEvent) => {
      if (!dragged) return
      event.preventDefault()
      event.stopPropagation()
    }

    node.addEventListener('pointerdown', onPointerDown)
    node.addEventListener('click', onClick, true)
    return () => {
      stopFollowing()
      node.removeEventListener('pointerdown', onPointerDown)
      node.removeEventListener('click', onClick, true)
    }
  }, [])

  return ref
}
