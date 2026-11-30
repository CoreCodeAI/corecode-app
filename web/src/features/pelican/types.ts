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

/** One scheduled drawing attempt, as `/pelican/data.json` records it. */
export interface PelicanRun {
  /** Unix seconds when the run started. */
  at: number
  /** The model this run asked for; absent from runs recorded before it was kept. */
  model?: string | null
  /** Whether the answer had a complete drawing and was not cut off. */
  ok: boolean
  /** Output tokens billed for the run. */
  out: number | null
  /** Reasoning tokens billed for the run. */
  reasoning: number | null
  /** Total seconds from request to final token. */
  s: number | null
  /** Seconds until the first token arrived. */
  ttft: number | null
  /** Upstream finish reason, when reported. */
  finish: string | null
  /** File under `runs/<slug>/` holding the raw answer. */
  file: string | null
  /** Size of that file in bytes. */
  bytes: number | null
  /** Failure message, when reported. */
  error: string | null
}

/** One model group under test. */
export interface PelicanGroup {
  slug: string
  name: string
  /** The model the group draws with now; groups may draw with different models. */
  model: string
  /** Oldest first, up to 96 runs. */
  runs: PelicanRun[]
}

/** Snapshot of every group's scheduled drawings. */
export interface PelicanData {
  /** Unix seconds when the data was last written. */
  updated: number
  /** Seconds between runs. */
  interval: number
  groups: PelicanGroup[]
}
