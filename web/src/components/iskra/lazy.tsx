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
/**
 * CoreCode fork: entry points to the Iskra brand chunk (./iskra-brand). Each
 * renders its fallback until the chunk arrives; main.tsx starts that download
 * at boot on Iskra's site, beside the brand stylesheet.
 */
import { lazy, Suspense, type ReactNode } from 'react'

const brand = () => import('./iskra-brand')

const LazyLogo = lazy(() => brand().then((m) => ({ default: m.IskraLogo })))
const LazyAttribution = lazy(() =>
  brand().then((m) => ({ default: m.IskraAttribution }))
)
const LazyAuthLayout = lazy(() =>
  brand().then((m) => ({ default: m.IskraAuthLayout }))
)

export function IskraLogo(props: {
  className?: string
  showWordmark?: boolean
  fallback?: ReactNode
}) {
  return (
    <Suspense fallback={props.fallback ?? null}>
      <LazyLogo className={props.className} showWordmark={props.showWordmark} />
    </Suspense>
  )
}

export function IskraAttribution(props: { className?: string }) {
  return (
    <Suspense fallback={null}>
      <LazyAttribution className={props.className} />
    </Suspense>
  )
}

export function IskraAuthLayout(props: { children: ReactNode }) {
  return (
    <Suspense fallback={null}>
      <LazyAuthLayout>{props.children}</LazyAuthLayout>
    </Suspense>
  )
}
