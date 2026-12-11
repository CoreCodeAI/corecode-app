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
import type { ChannelCacheInsights } from '../types'
import { UpstreamCacheGroups } from './upstream-cache-groups'

/**
 * The cache view on its own: each billing group's input-weighted cache rate
 * by channel, the same table the upstream tab carries as one panel.
 */
export function ChannelCacheTab(props: {
  data: ChannelCacheInsights | undefined
}) {
  return (
    <div className='grid gap-4'>
      <UpstreamCacheGroups data={props.data} />
    </div>
  )
}
