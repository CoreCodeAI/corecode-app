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
 * CoreCode fork: the newcomer plan's network limit, which ran from 2026-11-21
 * to 2026-12-02. Logs of that time still carry its mark, so the usage log
 * still explains them.
 */

/** How a gated request was funded: the balance, another plan, or not at all. */
export type PlanGateKind = 'wallet' | 'other_plan' | 'refused'
