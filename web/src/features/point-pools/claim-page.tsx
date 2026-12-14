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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  CheckCircle2,
  Clock,
  KeyRound,
  Ticket,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { handleServerError } from '@/lib/handle-server-error'

import {
  claimPointPool,
  formatClaimWindowRange,
  previewPointPoolClaim,
  refreshAuthUser,
} from './api'
import { POINT_POOL_STATUS } from './types'

interface ClaimPointPoolPageProps {
  code: string
}

export function ClaimPointPoolPage({ code }: ClaimPointPoolPageProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [claiming, setClaiming] = useState(false)
  const [claimedResult, setClaimedResult] = useState<{
    pool_name: string
    quota: number
  } | null>(null)

  const previewQuery = useQuery({
    queryKey: ['point-pool-preview', code],
    queryFn: () => previewPointPoolClaim(code),
    retry: false,
  })

  const preview = previewQuery.data

  const handleClaim = async () => {
    setClaiming(true)
    try {
      const res = await claimPointPool(code)
      await refreshAuthUser()
      await queryClient.invalidateQueries({
        queryKey: ['point-pool-preview', code],
      })
      await queryClient.invalidateQueries({
        queryKey: ['my-point-pool-claims'],
      })
      setClaimedResult({ pool_name: res.pool_name, quota: res.quota })
      toast.success(
        t('Claimed {{amount}} from {{name}}', {
          amount: formatQuotaWithCurrency(res.quota),
          name: res.pool_name,
        })
      )
    } catch (error) {
      handleServerError(error, t('Failed to claim point pool'))
    } finally {
      setClaiming(false)
    }
  }

  const getPreviewBadge = (): {
    label: string
    variant: 'success' | 'neutral' | 'danger' | 'warning'
  } => {
    if (!preview) return { label: t('Paused or Closed'), variant: 'neutral' }
    if (preview.already_claimed || claimedResult) {
      return { label: t('Claimed'), variant: 'success' }
    }
    if (preview.status !== POINT_POOL_STATUS.ACTIVE) {
      return { label: t('Paused or Closed'), variant: 'neutral' }
    }
    if (preview.expired) {
      return { label: t('Expired'), variant: 'danger' }
    }
    if (!preview.in_window) {
      return { label: t('Outside Open Window'), variant: 'warning' }
    }
    if (preview.remaining_budget < preview.per_user_quota) {
      return { label: t('Exhausted'), variant: 'danger' }
    }
    return { label: t('Ready to Claim'), variant: 'success' }
  }

  const getClaimHint = (): string => {
    if (!preview) return ''
    if (preview.claimable) {
      return t(
        'Each account can claim this point pool once. Quota is credited immediately.'
      )
    }
    if (!preview.in_window) {
      return t(
        'This point pool can only be claimed during its scheduled open hours.'
      )
    }
    return t('This point pool is currently unavailable to claim.')
  }

  const renderContent = () => {
    if (previewQuery.isPending) {
      return (
        <div className='bg-card text-muted-foreground rounded-xl border p-10 text-center text-sm'>
          {t('Loading...')}
        </div>
      )
    }
    if (previewQuery.isError || !preview) {
      return (
        <div className='bg-card space-y-4 rounded-xl border p-8 text-center'>
          <h2 className='text-lg font-semibold'>{t('Point pool not found')}</h2>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Please check the claim link or ask your instructor for a valid claim code.'
            )}
          </p>
          <Button variant='outline' render={<Link to='/dashboard' />}>
            {t('Back to Overview')}
          </Button>
        </div>
      )
    }
    const badge = getPreviewBadge()
    return (
      <div className='bg-card overflow-hidden rounded-xl border'>
        <div className='space-y-4 p-6'>
          <div className='flex flex-wrap items-start justify-between gap-3'>
            <div className='space-y-1'>
              <div className='text-primary inline-flex items-center gap-1.5 text-xs font-medium'>
                <Ticket className='size-3.5' />
                {t('Campus Pass Quota Voucher')}
              </div>
              <h2 className='text-xl font-bold tracking-tight'>
                {preview.name}
              </h2>
              {preview.creator_name && (
                <p className='text-muted-foreground text-xs'>
                  {t('Issued by {{name}}', {
                    name: preview.creator_name,
                  })}
                </p>
              )}
            </div>

            <div className='text-right tabular-nums'>
              <div className='text-muted-foreground text-xs'>
                {t('Quota Per Student')}
              </div>
              <div className='text-primary text-2xl font-bold'>
                {formatQuotaWithCurrency(preview.per_user_quota)}
              </div>
            </div>
          </div>

          <div className='flex flex-wrap items-center gap-2 text-xs'>
            <StatusBadge
              label={badge.label}
              variant={badge.variant}
              copyable={false}
            />

            {preview.schedule_enabled && (
              <span className='text-muted-foreground inline-flex items-center gap-1 tabular-nums'>
                <Clock className='size-3.5' />
                {preview.schedule_start_at > 0 && preview.schedule_end_at > 0
                  ? formatClaimWindowRange(
                      preview.schedule_start_at,
                      preview.schedule_end_at,
                      locale
                    )
                  : `${preview.schedule_start}–${preview.schedule_end}`}
              </span>
            )}

            {preview.models && (
              <span className='text-muted-foreground'>
                {t('Models')}: {preview.models}
              </span>
            )}
          </div>
        </div>

        <div className='border-t border-dashed border-[var(--campus-border-dashed)] bg-[var(--campus-stub-bg)] p-6'>
          {claimedResult || preview.already_claimed ? (
            <div className='space-y-4'>
              <div className='text-success flex items-center gap-2 text-sm font-medium'>
                <CheckCircle2 className='size-4' />
                {t(
                  'Quota has been added to your account. You can start using Cindy or create a personal API key.'
                )}
              </div>
              <div className='flex flex-wrap gap-2'>
                <Button render={<Link to='/dashboard' />}>
                  {t('Go to Overview')}
                  <ArrowRight className='ml-1.5 size-4' />
                </Button>
                <Button variant='outline' render={<Link to='/keys' />}>
                  <KeyRound className='size-4' data-icon='inline-start' />
                  {t('Manage API Keys')}
                </Button>
              </div>
            </div>
          ) : (
            <div className='flex flex-wrap items-center justify-between gap-3'>
              <p className='text-muted-foreground text-xs'>{getClaimHint()}</p>
              <Button
                disabled={!preview.claimable || claiming}
                onClick={handleClaim}
              >
                {claiming ? t('Claiming...') : t('Claim Quota Now')}
              </Button>
            </div>
          )}
        </div>
      </div>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Claim Point Pool')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto max-w-2xl'>{renderContent()}</div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
