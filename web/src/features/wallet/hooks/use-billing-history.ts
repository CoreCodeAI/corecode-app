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
import i18next from 'i18next'
import { useState, useEffect, useCallback, useRef } from 'react'
import { toast } from 'sonner'

import { useIsAdmin } from '@/hooks/use-admin'
import { useDebounce } from '@/hooks/use-debounce'
import { handleServerError } from '@/lib/handle-server-error'

import {
  getUserBillingHistory,
  getAllBillingHistory,
  getTopupReceipt,
  completeOrder,
  isApiSuccess,
} from '../api'
import { openPendingPage } from '../lib/payment'
import type { TopupRecord } from '../types'

/**
 * Whether Stripe holds a receipt for an order: one Stripe took the payment
 * for. A refunded order keeps its receipt, which then shows the refund.
 */
export function hasStripeReceipt(record: TopupRecord): boolean {
  return (
    record.payment_provider === 'stripe' &&
    (record.status === 'success' || record.status === 'refunded')
  )
}

/**
 * Whether an order can have a Stripe invoice: Stripe took the payment and it
 * was not refunded.
 */
export function hasStripeInvoice(record: TopupRecord): boolean {
  return record.payment_provider === 'stripe' && record.status === 'success'
}

/**
 * Whose orders the list shows. An admin's list reads every user's orders when
 * set to `all`; everyone else, and an admin on `self`, sees their own.
 */
export type BillingHistoryScope = 'self' | 'all'

// ============================================================================
// Billing History Hook
// ============================================================================

interface UseBillingHistoryOptions {
  /** Initial page number */
  initialPage?: number
  /** Initial page size */
  initialPageSize?: number
  /**
   * Fetch only while true, and fetch afresh each time it turns true: an order
   * placed after the wallet mounted must be in the list when it opens.
   */
  enabled?: boolean
}

export function useBillingHistory(options: UseBillingHistoryOptions = {}) {
  const { initialPage = 1, initialPageSize = 10, enabled = true } = options
  const isAdmin = useIsAdmin()

  const [records, setRecords] = useState<TopupRecord[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(initialPage)
  const [pageSize, setPageSize] = useState(initialPageSize)
  const [keyword, setKeyword] = useState('')
  // An admin opens the wallet for their own orders; every user's orders
  // buried them a hundred pages deep.
  const [scope, setScope] = useState<BillingHistoryScope>('self')
  const readsAllOrders = isAdmin && scope === 'all'
  const debouncedKeyword = useDebounce(keyword)
  const requestIdRef = useRef(0)
  const [loading, setLoading] = useState(false)
  const [completing, setCompleting] = useState(false)
  // The order whose receipt is being fetched, so its button shows progress.
  const [openingReceipt, setOpeningReceipt] = useState<string | null>(null)
  const [wasEnabled, setWasEnabled] = useState(enabled)

  // Drop the list from the last opening before it can paint.
  if (enabled !== wasEnabled) {
    setWasEnabled(enabled)
    if (enabled) {
      setRecords([])
      setTotal(0)
      setLoading(true)
    }
  }

  /**
   * Fetch billing history
   */
  const fetchBillingHistory = useCallback(async () => {
    const requestId = ++requestIdRef.current
    setLoading(true)
    try {
      const response = readsAllOrders
        ? await getAllBillingHistory(page, pageSize, debouncedKeyword)
        : await getUserBillingHistory(page, pageSize, debouncedKeyword)

      if (requestId !== requestIdRef.current) return

      if (isApiSuccess(response) && response.data) {
        setRecords(response.data.items || [])
        setTotal(response.data.total || 0)
      } else {
        handleServerError(response, i18next.t('Failed to load billing history'))
        setRecords([])
        setTotal(0)
      }
    } catch (error) {
      if (requestId !== requestIdRef.current) return
      handleServerError(error, i18next.t('Failed to load billing history'))
      setRecords([])
      setTotal(0)
    } finally {
      if (requestId === requestIdRef.current) {
        setLoading(false)
      }
    }
  }, [debouncedKeyword, readsAllOrders, page, pageSize])

  /**
   * Complete a pending order (admin only)
   */
  const handleCompleteOrder = useCallback(
    async (tradeNo: string) => {
      if (!isAdmin) {
        toast.error(i18next.t('Admin access required'))
        return false
      }

      setCompleting(true)
      try {
        const response = await completeOrder({ trade_no: tradeNo })
        if (isApiSuccess(response)) {
          toast.success(i18next.t('Order completed successfully'))
          // Refresh the list
          await fetchBillingHistory()
          return true
        } else {
          handleServerError(response, i18next.t('Failed to complete order'))
          return false
        }
      } catch (error) {
        handleServerError(error, i18next.t('Failed to complete order'))
        return false
      } finally {
        setCompleting(false)
      }
    },
    [isAdmin, fetchBillingHistory]
  )

  /**
   * Open an order's Stripe receipt in a new tab. The tab opens on the click,
   * before the link is known, so the browser does not block it.
   */
  const handleOpenReceipt = useCallback(async (tradeNo: string) => {
    const tab = openPendingPage(i18next.t('Opening the Stripe receipt…'))
    setOpeningReceipt(tradeNo)
    try {
      const response = await getTopupReceipt(tradeNo)
      if (isApiSuccess(response) && response.data?.url) {
        tab.go(response.data.url)
        return
      }
      tab.close()
      handleServerError(response, i18next.t('Failed to load the receipt'))
    } catch (error) {
      tab.close()
      handleServerError(error, i18next.t('Failed to load the receipt'))
    } finally {
      setOpeningReceipt(null)
    }
  }, [])

  /**
   * Change page
   */
  const handlePageChange = useCallback((newPage: number) => {
    setPage(newPage)
  }, [])

  /**
   * Change page size
   */
  const handlePageSizeChange = useCallback((newPageSize: number) => {
    setPageSize(newPageSize)
    setPage(1) // Reset to first page when changing page size
  }, [])

  /**
   * Switch between the admin's own orders and every user's
   */
  const handleScopeChange = useCallback((newScope: BillingHistoryScope) => {
    requestIdRef.current += 1
    setScope(newScope)
    setPage(1)
  }, [])

  /**
   * Search by keyword
   */
  const handleSearch = useCallback((newKeyword: string) => {
    requestIdRef.current += 1
    setKeyword(newKeyword)
    setPage(1) // Reset to first page when searching
  }, [])

  // Fetch data after the search draft has settled.
  useEffect(() => {
    if (!enabled || keyword !== debouncedKeyword) return

    fetchBillingHistory()
  }, [debouncedKeyword, enabled, fetchBillingHistory, keyword])

  return {
    records,
    total,
    page,
    pageSize,
    keyword,
    loading,
    completing,
    openingReceipt,
    isAdmin,
    scope,
    readsAllOrders,
    handlePageChange,
    handlePageSizeChange,
    handleSearch,
    handleScopeChange,
    handleCompleteOrder,
    handleOpenReceipt,
    refresh: fetchBillingHistory,
  }
}
