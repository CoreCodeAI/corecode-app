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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import {
  countryOptions,
  createStripeInvoice,
  getStripeInvoice,
  stripeInvoiceBuyerSchema,
  type StripeInvoice,
  type StripeInvoiceBuyer,
} from '../../lib/stripe-invoice'

const EMPTY_BUYER: StripeInvoiceBuyer = {
  name: '',
  tax_id: '',
  country: '',
  line1: '',
  line2: '',
  city: '',
  state: '',
  postal_code: '',
}

/**
 * The Stripe invoice of one paid order: its PDF once issued, and before that
 * the form that says who it is billed to.
 */
export function StripeInvoiceDialog(props: {
  tradeNo: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['wallet', 'stripe-invoice', props.tradeNo],
    queryFn: () =>
      getStripeInvoice(props.tradeNo, t('Failed to load the invoice')),
    // The link expires and the form must start from the latest buyer.
    gcTime: 0,
    refetchOnWindowFocus: false,
    retry: false,
    meta: { errorToast: false },
  })
  const issue = useMutation({
    mutationFn: (buyer: StripeInvoiceBuyer) =>
      createStripeInvoice(
        props.tradeNo,
        buyer,
        t('Failed to load the invoice')
      ),
  })
  const issued = issue.data ?? (query.data?.url ? query.data : null)

  return (
    <Dialog
      open
      onOpenChange={(open) => !open && props.onClose()}
      title={t('Invoice')}
      description={t(
        'A Stripe invoice in English for this order, as a PDF. It is not a Chinese VAT invoice.'
      )}
      contentClassName='sm:max-w-lg'
    >
      {query.isPending && (
        <div className='space-y-3' role='status' aria-label={t('Loading...')}>
          <Skeleton className='h-9 w-full' />
          <Skeleton className='h-9 w-full' />
          <Skeleton className='h-9 w-full' />
        </div>
      )}
      {query.isError && (
        <ErrorState
          className='min-h-0'
          title={t('Failed to load the invoice')}
          description={query.error.message}
          onRetry={() => void query.refetch()}
        />
      )}
      {issued && <IssuedInvoice invoice={issued} />}
      {query.data && !issued && (
        <BuyerForm
          buyer={query.data.buyer ?? EMPTY_BUYER}
          submitting={issue.isPending}
          onSubmit={(buyer) => issue.mutate(buyer)}
        />
      )}
    </Dialog>
  )
}

function IssuedInvoice(props: { invoice: StripeInvoice }) {
  const { t } = useTranslation()
  return (
    <div className='flex flex-wrap items-center justify-between gap-3'>
      <p className='text-sm' role='status'>
        {t('Invoice {{number}} is ready.', {
          number: props.invoice.number ?? '',
        })}
      </p>
      <Button
        nativeButton={false}
        render={
          <a
            href={props.invoice.url}
            target='_blank'
            rel='noopener noreferrer'
          />
        }
      >
        <Download data-icon='inline-start' aria-hidden='true' />
        {t('Download PDF')}
      </Button>
    </div>
  )
}

function BuyerForm(props: {
  buyer: StripeInvoiceBuyer
  submitting: boolean
  onSubmit: (buyer: StripeInvoiceBuyer) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const countries = useMemo(() => countryOptions(locale), [locale])
  const noteId = useId()
  const form = useForm<StripeInvoiceBuyer>({
    resolver: zodResolver(stripeInvoiceBuyerSchema),
    defaultValues: props.buyer,
  })
  const fields: {
    name: Exclude<keyof StripeInvoiceBuyer, 'country'>
    label: string
    autoComplete: string
    half?: boolean
  }[] = [
    {
      name: 'line1',
      label: `${t('Street address')} *`,
      autoComplete: 'address-line1',
    },
    {
      name: 'line2',
      label: t('Apartment, suite or floor'),
      autoComplete: 'address-line2',
    },
    {
      name: 'city',
      label: t('City'),
      autoComplete: 'address-level2',
      half: true,
    },
    {
      name: 'state',
      label: t('State or province'),
      autoComplete: 'address-level1',
      half: true,
    },
    {
      name: 'postal_code',
      label: t('Postal code'),
      autoComplete: 'postal-code',
      half: true,
    },
    {
      name: 'tax_id',
      label: t('Tax ID, such as a VAT number'),
      autoComplete: 'off',
      half: true,
    },
  ]

  function textField(field: (typeof fields)[number]) {
    return (
      <FormField
        key={field.name}
        control={form.control}
        name={field.name}
        render={({ field: input }) => (
          <FormItem className={cn(!field.half && 'sm:col-span-2')}>
            <FormLabel>{field.label}</FormLabel>
            <FormControl>
              <Input
                maxLength={100}
                autoComplete={field.autoComplete}
                {...input}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    )
  }

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit(props.onSubmit)}
        className='grid gap-4 sm:grid-cols-2'
        aria-describedby={noteId}
        noValidate
      >
        {textField({
          name: 'name',
          label: `${t('Company or individual name')} *`,
          autoComplete: 'organization',
        })}
        <FormField
          control={form.control}
          name='country'
          render={({ field }) => (
            <FormItem className='sm:col-span-2'>
              <FormLabel>{t('Country or region')} *</FormLabel>
              <FormControl>
                <NativeSelect
                  className='w-full'
                  autoComplete='country'
                  {...field}
                >
                  <NativeSelectOption value='' disabled>
                    {t('Select a country or region')}
                  </NativeSelectOption>
                  {countries.map((country) => (
                    <NativeSelectOption
                      key={country.value}
                      value={country.value}
                    >
                      {country.label}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        {fields.map(textField)}
        <p id={noteId} className='text-muted-foreground text-xs sm:col-span-2'>
          {t(
            'Check these details: an issued invoice cannot be changed. An order with a Stripe invoice can no longer be used for a VAT invoice.'
          )}
        </p>
        <Button
          type='submit'
          className='sm:col-span-2 sm:justify-self-end'
          disabled={props.submitting}
          aria-busy={props.submitting}
        >
          {props.submitting && (
            <Spinner data-icon='inline-start' aria-hidden='true' />
          )}
          {t('Issue invoice')}
        </Button>
      </form>
    </Form>
  )
}
