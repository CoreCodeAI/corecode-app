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
import { describe, expect, test } from 'vitest'

import type { ChainDepositNetwork, ChainDepositTransfer } from '../types'
import {
  chainDepositAddressGroups,
  chainDepositSteps,
  chainDepositTokenUrl,
  chainDepositTxUrl,
  shownChainDepositTransfer,
  splitDepositAddress,
  usableChainDepositNetworks,
} from './chain-deposit'

const bsc: ChainDepositNetwork = {
  network: 'bsc',
  name: 'BNB Smart Chain',
  chain_id: 56,
  tokens: [{ symbol: 'USDT', contract: '0x55d3', decimals: 18 }],
}

describe('chain deposit helpers', () => {
  test('lists only networks that name a token', () => {
    const empty: ChainDepositNetwork = { ...bsc, network: 'base', tokens: [] }
    expect(usableChainDepositNetworks([bsc, empty])).toEqual([bsc])
    expect(usableChainDepositNetworks(undefined)).toEqual([])
  })

  test('links a token to its chain explorer', () => {
    expect(chainDepositTokenUrl(56, '0x55d3')).toBe(
      'https://bscscan.com/token/0x55d3'
    )
    expect(chainDepositTokenUrl(42161, '0xaf88')).toBe(
      'https://arbiscan.io/token/0xaf88'
    )
    expect(chainDepositTokenUrl(728126428, 'TR7NHq')).toBe(
      'https://tronscan.org/#/token20/TR7NHq'
    )
    expect(chainDepositTokenUrl(8453, '0x1')).toBeNull()
  })

  test('links a transaction to its chain explorer', () => {
    expect(chainDepositTxUrl(56, '0x81b4')).toBe(
      'https://bscscan.com/tx/0x81b4'
    )
    expect(chainDepositTxUrl(728126428, 'a1b2')).toBe(
      'https://tronscan.org/#/transaction/a1b2'
    )
    expect(chainDepositTxUrl(8453, '0x1')).toBeNull()
  })

  test('shows the EVM address with its networks, then TRON with its own address', () => {
    const arbitrum: ChainDepositNetwork = {
      ...bsc,
      network: 'arbitrum',
      name: 'Arbitrum One',
      chain_id: 42161,
    }
    const tron: ChainDepositNetwork = {
      network: 'tron',
      name: 'TRON (TRC-20)',
      chain_id: 728126428,
      address: 'TWer2Ygk5TEheHp3TPuYeqxmB6SsGZmaL6',
      tokens: [{ symbol: 'USDT', contract: 'TR7NHq', decimals: 6 }],
    }
    const deposit = {
      user_id: 1,
      address: '0xf39F',
      networks: [bsc, tron, arbitrum],
    }
    expect(chainDepositAddressGroups(deposit)).toEqual([
      { key: 'evm', address: '0xf39F', networks: [bsc, arbitrum] },
      { key: 'tron', address: tron.address, networks: [tron] },
    ])
  })

  test('shows only the EVM address when the service offers no TRON', () => {
    const deposit = { user_id: 1, address: '0xf39F', networks: [bsc] }
    expect(chainDepositAddressGroups(deposit)).toEqual([
      { key: 'evm', address: '0xf39F', networks: [bsc] },
    ])
    expect(chainDepositAddressGroups(undefined)).toEqual([])
  })

  test('walks a transfer through its three steps', () => {
    expect(chainDepositSteps('confirming')).toEqual([
      'done',
      'active',
      'pending',
    ])
    expect(chainDepositSteps('crediting')).toEqual(['done', 'done', 'active'])
    expect(chainDepositSteps('waiting')).toEqual(['done', 'done', 'held'])
    expect(chainDepositSteps('credited')).toEqual(['done', 'done', 'done'])
  })

  test('follows only the newest transfer, while open or credited in the last half hour', () => {
    const now = 1_800_000_000
    const transfer = (
      stage: ChainDepositTransfer['stage'],
      age: number
    ): ChainDepositTransfer => ({
      network: 'bsc',
      network_name: 'BNB Smart Chain',
      token: 'USDT',
      amount: '5',
      tx_hash: `0x${stage}${age}`,
      seen_at: now - age,
      stage,
    })
    const recent = transfer('credited', 60)
    const old = transfer('credited', 31 * 60)
    const open = transfer('confirming', 2 * 3600)
    expect(shownChainDepositTransfer([open, recent, old], now)).toBe(recent)
    // An older open transfer does not come back once a newer one is done.
    expect(shownChainDepositTransfer([old, open], now)).toBeNull()
    expect(shownChainDepositTransfer([open], now)).toBe(open)
    expect(shownChainDepositTransfer(undefined, now)).toBeNull()
  })

  test('splits an address into its first and last six characters', () => {
    const address = '0xa60e2385a464C40e59117DC60fB60603A3155658'
    const parts = splitDepositAddress(address)
    expect(parts).toEqual({
      head: '0xa60e23',
      middle: '85a464C40e59117DC60fB60603A3',
      tail: '155658',
    })
    expect(parts.head + parts.middle + parts.tail).toBe(address)
    expect(splitDepositAddress('0x1234')).toEqual({
      head: '0x1234',
      middle: '',
      tail: '',
    })
  })
})
