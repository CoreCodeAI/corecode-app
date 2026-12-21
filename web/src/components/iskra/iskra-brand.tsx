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
 * CoreCode fork: Iskra's brand pieces, shown only under its site theme
 * (src/lib/site.ts). They are one lazily loaded chunk, reached through
 * `./lazy`, so corecode.live never downloads them. They style themselves
 * through the `iskra-*` classes in src/styles/iskra.css, which loads with them.
 */
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { useSystemConfig } from '@/hooks/use-system-config'
import { cn } from '@/lib/utils'

/** Where this console's source is published, as AGPLv3 §13 requires. */
export const CONSOLE_SOURCE_URL = 'https://github.com/CoreCodeAI/corecode-app'
export const NEW_API_URL = 'https://github.com/QuantumNous/new-api'

/** The spark mark and the ИСКРА·API wordmark, as on the marketing site. */
export function IskraLogo(props: {
  className?: string
  showWordmark?: boolean
}) {
  const { i18n } = useTranslation()
  const word = i18n.language?.startsWith('ru') ? 'ИСКРА' : 'ISKRA'
  return (
    <span className={cn('iskra-logo', props.className)}>
      <svg viewBox='0 0 32 32' className='iskra-logo-mark' aria-hidden='true'>
        <defs>
          <radialGradient id='iskra-core' cx='50%' cy='50%' r='50%'>
            <stop offset='0%' stopColor='#fff6e6' />
            <stop offset='35%' stopColor='#ffc061' />
            <stop offset='100%' stopColor='#ff3d2e' stopOpacity='0' />
          </radialGradient>
          <linearGradient id='iskra-ray' x1='0' x2='1'>
            <stop offset='0%' stopColor='#ff7a1a' stopOpacity='0' />
            <stop offset='50%' stopColor='#ffc061' />
            <stop offset='100%' stopColor='#ff7a1a' stopOpacity='0' />
          </linearGradient>
        </defs>
        <circle cx='16' cy='16' r='11' fill='url(#iskra-core)' />
        <path
          d='M16 2 L17.4 14.6 L30 16 L17.4 17.4 L16 30 L14.6 17.4 L2 16 L14.6 14.6 Z'
          fill='#fff3df'
        />
        <rect x='0' y='15.4' width='32' height='1.2' fill='url(#iskra-ray)' />
      </svg>
      {props.showWordmark !== false && (
        <span className='iskra-wordmark'>
          {word}
          <span className='iskra-wordmark-dot'>·</span>API
        </span>
      )}
    </span>
  )
}

/**
 * The AGPLv3 §7 attribution and §13 source link. The text stays English, as
 * the license notice it carries is written.
 */
export function IskraAttribution(props: { className?: string }) {
  const { systemName } = useSystemConfig()
  return (
    <p className={cn('iskra-attribution', props.className)}>
      {systemName} is based on{' '}
      <a href={NEW_API_URL} target='_blank' rel='noopener noreferrer'>
        New API
      </a>
      . Frontend design and development by New API contributors. ·{' '}
      <a href={CONSOLE_SOURCE_URL} target='_blank' rel='noopener noreferrer'>
        Source code (AGPLv3)
      </a>
    </p>
  )
}

/**
 * The sign-in and sign-up shell: the logo back to the marketing site (a full
 * page load, since `/` is that site), one glass card, and the attribution.
 */
export function IskraAuthLayout(props: { children: React.ReactNode }) {
  const { t } = useTranslation()
  return (
    <div className='iskra-auth'>
      <div aria-hidden='true' className='iskra-auth-glow' />
      <header className='iskra-auth-header'>
        <a href='/' aria-label={t('Go to home')}>
          <IskraLogo />
        </a>
        <LanguageSwitcher />
      </header>
      <main className='iskra-auth-main'>
        <div className='iskra-auth-card'>
          <div className='flex flex-col space-y-2'>{props.children}</div>
        </div>
      </main>
      <footer className='iskra-auth-footer'>
        <IskraAttribution />
      </footer>
    </div>
  )
}
