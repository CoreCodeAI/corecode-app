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
import type { ConsoleSurface } from '@/lib/site'
import { useSystemConfigStore } from '@/stores/system-config-store'

/**
 * CoreCode fork: whether this site hides a CoreCode-only surface, from the
 * `console_hidden_surfaces` the last `/api/status` read stored. It reads the
 * system-config store, so a leaf component needs no query client.
 */
export function useSurfaceHidden(surface: ConsoleSurface): boolean {
  return useSystemConfigStore(
    (state) => state.config.hiddenSurfaces?.includes(surface) ?? false
  )
}
