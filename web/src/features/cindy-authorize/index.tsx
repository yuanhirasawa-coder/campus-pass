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
import { useMutation, useQuery } from '@tanstack/react-query'
import { useSearch } from '@tanstack/react-router'
import { MonitorSmartphone } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { AuthLayout } from '@/features/auth/auth-layout'
import { api } from '@/lib/api'
import {
  getServerErrorMessage,
  requireServerSuccess,
} from '@/lib/server-error-message'

type CindyAuthorizePreview = {
  site_name: string
  site_url: string
  client_name: string
  device_name: string
  redirect_uri: string
  scopes: string[]
  user: { id: number; username: string; display_name?: string }
}

type ApiEnvelope<T> = { success: boolean; message?: string; data: T }

export function CindyAuthorize() {
  const { t } = useTranslation()
  const search = useSearch({ from: '/cindy/authorize' })

  const preview = useQuery({
    queryKey: ['cindy-authorize', search],
    queryFn: async () => {
      const response = await api.get<ApiEnvelope<CindyAuthorizePreview>>(
        '/api/cindy/authorize',
        { params: search }
      )
      return requireServerSuccess(response.data).data
    },
    retry: false,
    meta: { errorToast: false },
  })

  const decision = useMutation({
    mutationFn: async (approve: boolean) => {
      const response = await api.post<ApiEnvelope<{ redirect_to: string }>>(
        '/api/cindy/authorize',
        { ...search, approve }
      )
      return requireServerSuccess(response.data).data
    },
    meta: { errorToast: false },
    onSuccess: (data) => {
      // The server validated this loopback URL; it carries only the one-time
      // code and state back to the desktop app on this computer.
      window.location.replace(data.redirect_to)
    },
  })

  if (preview.isPending) {
    return (
      <AuthLayout>
        <LoadingState message={t('Checking authorization request...')} />
      </AuthLayout>
    )
  }

  if (preview.isError) {
    return (
      <AuthLayout>
        <ErrorState
          title={t('This authorization request is invalid')}
          description={getServerErrorMessage(preview.error)}
        />
      </AuthLayout>
    )
  }

  const info = preview.data
  const accountName = info.user.display_name || info.user.username
  const finished = decision.isSuccess

  return (
    <AuthLayout>
      <div className='w-full space-y-6'>
        <div className='flex flex-col items-center space-y-3 text-center'>
          <div className='bg-muted flex h-14 w-14 items-center justify-center rounded-2xl'>
            <MonitorSmartphone className='h-7 w-7' aria-hidden='true' />
          </div>
          <h2 className='text-2xl font-semibold tracking-tight'>
            {t('Authorize {{client}} on this computer', {
              client: info.client_name,
            })}
          </h2>
        </div>

        <dl className='bg-muted/40 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-lg p-4 text-sm'>
          <dt className='text-muted-foreground'>{t('Site')}</dt>
          <dd className='break-all'>
            {info.site_name} ({info.site_url})
          </dd>
          <dt className='text-muted-foreground'>{t('Signed in as')}</dt>
          <dd className='break-all'>
            {accountName} (ID {info.user.id})
          </dd>
          <dt className='text-muted-foreground'>{t('Device')}</dt>
          <dd className='break-all'>{info.device_name}</dd>
          <dt className='text-muted-foreground'>{t('Returns to')}</dt>
          <dd className='break-all'>{info.redirect_uri}</dd>
        </dl>

        <div className='space-y-2 text-sm'>
          <p className='font-medium'>{t('Cindy will be able to:')}</p>
          <ul className='text-muted-foreground list-disc space-y-1 pl-5'>
            <li>
              {t(
                'Use the models available to your account, charged to your balance'
              )}
            </li>
            <li>{t('View your account name and remaining balance')}</li>
          </ul>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Cindy cannot manage your account or other API keys. You can revoke this device at any time in API Keys.'
            )}
          </p>
        </div>

        {decision.isError && (
          <p role='alert' className='text-destructive text-sm'>
            {getServerErrorMessage(decision.error)}
          </p>
        )}

        {finished ? (
          <p role='status' className='text-center text-sm'>
            {t('Returning to Cindy. You can close this page.')}
          </p>
        ) : (
          <div className='flex gap-3'>
            <Button
              variant='outline'
              className='flex-1'
              disabled={decision.isPending}
              onClick={() => decision.mutate(false)}
            >
              {t('Deny')}
            </Button>
            <Button
              className='flex-1'
              disabled={decision.isPending}
              onClick={() => decision.mutate(true)}
            >
              {t('Authorize')}
            </Button>
          </div>
        )}
      </div>
    </AuthLayout>
  )
}
