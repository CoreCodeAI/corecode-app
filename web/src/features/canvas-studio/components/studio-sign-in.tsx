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
 * CoreCode fork: signs the Creation Studio in. The studio, another origin,
 * sends its visitor here with a PKCE challenge; the page trades the console
 * session for a one-time code and sends the browser back with it. There is
 * nothing to confirm: the server names the only origin the code goes to, and
 * only the browser that holds the verifier can use it.
 */
import { Loader2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { AuthLayout } from '@/features/auth/auth-layout'
import { authErrorMessage } from '@/lib/secure-verification'

import { createStudioSignInCode } from '../api'
import { studioReturnUrl } from '../lib/studio-return-url'

type StudioSignInProps = {
  codeChallenge?: string
  state?: string
}

export function StudioSignIn(props: StudioSignInProps) {
  const { t } = useTranslation()
  const { codeChallenge, state } = props
  const [error, setError] = useState('')
  const started = useRef(false)

  const signIn = useCallback(async () => {
    setError('')
    try {
      const issued = await createStudioSignInCode(codeChallenge ?? '')
      window.location.replace(
        studioReturnUrl(issued.origin, issued.code, state ?? '')
      )
    } catch (error: unknown) {
      setError(
        authErrorMessage(error, t('Unable to open the Creation Studio.'))
      )
    }
  }, [codeChallenge, state, t])

  useEffect(() => {
    if (started.current || !codeChallenge || !state) return
    started.current = true
    void signIn()
  }, [codeChallenge, signIn, state])

  if (!codeChallenge || !state) {
    return (
      <AuthLayout>
        <Alert variant='destructive'>
          <AlertDescription>
            {t(
              'This sign-in link is incomplete. Open the Creation Studio and sign in again.'
            )}
          </AlertDescription>
        </Alert>
      </AuthLayout>
    )
  }

  if (error) {
    return (
      <AuthLayout>
        <div className='w-full space-y-6'>
          <Alert variant='destructive'>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
          <Button className='w-full' onClick={() => void signIn()}>
            {t('Retry')}
          </Button>
        </div>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout>
      <div
        role='status'
        className='text-muted-foreground flex w-full items-center justify-center gap-2 text-sm'
      >
        <Loader2 className='h-4 w-4 animate-spin' />
        {t('Opening the Creation Studio…')}
      </div>
    </AuthLayout>
  )
}
