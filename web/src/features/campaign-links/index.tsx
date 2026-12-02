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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { CAMPAIGN_LINKS_KEY, getCampaignLinks } from './api'
import { LinkGenerator } from './components/link-generator'
import { LinkResult } from './components/link-result'
import { LinkStats } from './components/link-stats'
import { LinksTable } from './components/links-table'
import type { CampaignLink } from './types'

/**
 * Promotion links: /c/<slug> short links with utm tags, their QR codes, and
 * the sign-ups and payments each one brought. Any administrator makes links;
 * the figures carry revenue, so only root sees them.
 */
export function CampaignLinks() {
  const { t } = useTranslation()
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)
  const links = useQuery({
    queryKey: CAMPAIGN_LINKS_KEY,
    queryFn: getCampaignLinks,
  })
  const [created, setCreated] = useState<CampaignLink | null>(null)
  const page = links.data

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Promotion Links')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex flex-col gap-4'>
          <Card>
            <CardHeader>
              <CardTitle>{t('New promotion link')}</CardTitle>
              <CardDescription>
                {t(
                  'A short link that lands on the chosen page with utm tags, so each sign-up is credited to the platform, campaign and placement that brought it.'
                )}
              </CardDescription>
            </CardHeader>
            <CardContent>
              {page ? (
                <LinkGenerator page={page} onCreated={setCreated} />
              ) : (
                <p className='text-muted-foreground text-sm'>
                  {links.isError ? t('Could not be read') : t('Loading...')}
                </p>
              )}
            </CardContent>
          </Card>
          {created && (
            <Card>
              <CardHeader>
                <CardTitle>{t('Link created')}</CardTitle>
              </CardHeader>
              <CardContent>
                <LinkResult link={created} />
              </CardContent>
            </Card>
          )}
          {page && (
            <Card>
              <CardHeader>
                <CardTitle>{t('Links')}</CardTitle>
              </CardHeader>
              <CardContent>
                <LinksTable links={page.links} />
              </CardContent>
            </Card>
          )}
          {page && role >= ROLE.SUPER_ADMIN && (
            <Card>
              <CardHeader>
                <CardTitle>{t('Sign-ups by promotion link')}</CardTitle>
              </CardHeader>
              <CardContent>
                <LinkStats links={page.links} sources={page.sources} />
              </CardContent>
            </Card>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
