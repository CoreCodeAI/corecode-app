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
import { z } from 'zod'

import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

const line = z.string().trim().max(100, 'This field is too long')

/** Who a Stripe invoice is billed to. controller/topup_invoice.go checks it again. */
export const stripeInvoiceBuyerSchema = z.object({
  name: line.min(1, 'Enter the company or individual name'),
  tax_id: line,
  country: z.string().min(1, 'Select a country or region'),
  line1: line.min(1, 'Enter the street address'),
  line2: line,
  city: line,
  state: line,
  postal_code: line,
})

export type StripeInvoiceBuyer = z.infer<typeof stripeInvoiceBuyerSchema>

export interface StripeInvoice {
  /** The PDF's link, empty until the invoice is issued. It expires. */
  url: string
  number?: string
  /** The buyer on the customer's latest invoice, to start the form from. */
  buyer?: StripeInvoiceBuyer | null
}

type Envelope = { success: boolean; message?: string; data?: StripeInvoice }

function read(response: Envelope, fallback: string): StripeInvoice {
  if (!response.success || !response.data) {
    throw createServerError(response, fallback)
  }
  return response.data
}

export async function getStripeInvoice(
  tradeNo: string,
  fallback: string
): Promise<StripeInvoice> {
  const res = await api.get<Envelope>('/api/user/topup/invoice', {
    params: { trade_no: tradeNo },
  })
  return read(res.data, fallback)
}

export async function createStripeInvoice(
  tradeNo: string,
  buyer: StripeInvoiceBuyer,
  fallback: string
): Promise<StripeInvoice> {
  const res = await api.post<Envelope>('/api/user/topup/invoice', {
    trade_no: tradeNo,
    ...buyer,
  })
  return read(res.data, fallback)
}

// The ISO 3166-1 codes Stripe takes in an address.
const COUNTRY_CODES =
  'AD AE AF AG AI AL AM AO AQ AR AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CD CF CG CH CI CK CL CM CN CO CR CV CW CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HN HR HT HU ID IE IL IM IN IO IQ IS IT JE JM JO JP KE KG KH KI KM KN KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MK ML MM MN MO MQ MR MS MT MU MV MW MX MY MZ NA NC NE NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PY QA RE RO RS RU RW SA SB SC SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG US UY UZ VA VC VE VG VN VU WF WS XK YE YT ZA ZM ZW'

/** Country and region options, named and sorted in `locale`. */
export function countryOptions(
  locale?: string
): { value: string; label: string }[] {
  const names = new Intl.DisplayNames(locale, { type: 'region' })
  return COUNTRY_CODES.split(' ')
    .map((value) => ({ value, label: names.of(value) ?? value }))
    .sort((a, b) => a.label.localeCompare(b.label, locale))
}
