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
import { RotateCcw, Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { buildClaimUrl, getPointPoolAnalytics } from '../api'
import { POINT_POOL_STATUS, type PointPool } from '../types'
import { GraduatedMeter } from './graduated-meter'

function toDateInputValue(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function getDefaultRange(days: number): { start: string; end: string } {
  const end = new Date()
  const start = new Date(
    end.getFullYear(),
    end.getMonth(),
    end.getDate() - Math.max(0, days - 1)
  )
  return {
    start: toDateInputValue(start),
    end: toDateInputValue(end),
  }
}

function dateStartUnix(dateStr: string): number {
  if (!dateStr) return 0
  return Math.floor(new Date(`${dateStr}T00:00:00`).getTime() / 1000)
}

function dateEndUnix(dateStr: string): number {
  if (!dateStr) return 0
  return Math.floor(new Date(`${dateStr}T23:59:59`).getTime() / 1000)
}

function formatCompactTokens(value: number, locale?: string): string {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(1)}K`
  }
  return formatNumber(value, locale)
}

interface PoolAnalyticsPanelProps {
  /** Scope hint for subtitle copy. */
  scope?: 'admin' | 'teacher'
}

/**
 * Campus Pass period usage analytics panel (Pool + User + Date Range filters,
 * Token breakdown, API Call success/failure counts, USD consumption, and
 * overlapping point pools table).
 */
export function PoolAnalyticsPanel({
  scope = 'admin',
}: PoolAnalyticsPanelProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const initialRange = getDefaultRange(7)
  const [draftPoolId, setDraftPoolId] = useState('0')
  const [draftUserId, setDraftUserId] = useState('0')
  const [draftStart, setDraftStart] = useState(initialRange.start)
  const [draftEnd, setDraftEnd] = useState(initialRange.end)

  const [applied, setApplied] = useState({
    poolId: 0,
    userId: 0,
    startDate: initialRange.start,
    endDate: initialRange.end,
  })

  const analyticsQuery = useQuery({
    queryKey: [
      'point-pool-analytics',
      applied.poolId,
      applied.userId,
      applied.startDate,
      applied.endDate,
    ],
    queryFn: () =>
      getPointPoolAnalytics({
        pool_id: applied.poolId || undefined,
        user_id: applied.userId || undefined,
        start_timestamp: dateStartUnix(applied.startDate),
        end_timestamp: dateEndUnix(applied.endDate),
      }),
    staleTime: 20 * 1000,
  })

  const data = analyticsQuery.data

  const handleApply = () => {
    setApplied({
      poolId: Number(draftPoolId) || 0,
      userId: Number(draftUserId) || 0,
      startDate: draftStart,
      endDate: draftEnd,
    })
  }

  const handleReset = () => {
    const next = getDefaultRange(7)
    setDraftPoolId('0')
    setDraftUserId('0')
    setDraftStart(next.start)
    setDraftEnd(next.end)
    setApplied({
      poolId: 0,
      userId: 0,
      startDate: next.start,
      endDate: next.end,
    })
  }

  const applyQuickDays = (days: number) => {
    const next = getDefaultRange(days)
    setDraftStart(next.start)
    setDraftEnd(next.end)
    setApplied((prev) => ({
      ...prev,
      startDate: next.start,
      endDate: next.end,
    }))
  }

  const getStatusBadge = (
    pool: PointPool
  ): { label: string; variant: 'neutral' | 'warning' | 'success' } => {
    if (pool.status === POINT_POOL_STATUS.CLOSED) {
      return { label: t('Closed'), variant: 'neutral' }
    }
    if (pool.status === POINT_POOL_STATUS.PAUSED) {
      return { label: t('Paused'), variant: 'warning' }
    }
    return { label: t('Active'), variant: 'success' }
  }

  const renderPeriodPools = () => {
    if (analyticsQuery.isPending) {
      return (
        <div className='space-y-2'>
          <Skeleton className='h-12 w-full' />
          <Skeleton className='h-12 w-full' />
        </div>
      )
    }
    if (data && data.period_pools.length > 0) {
      return (
        <div className='divide-border border-border divide-y rounded-lg border'>
          {data.period_pools.map((pool) => {
            const badge = getStatusBadge(pool)
            const usedPct =
              pool.total_budget > 0
                ? (pool.used_budget / pool.total_budget) * 100
                : 0
            const remaining = Math.max(0, pool.total_budget - pool.used_budget)
            return (
              <div
                key={pool.id}
                className='grid items-center gap-3 px-4 py-3 sm:grid-cols-[minmax(0,1.4fr)_minmax(160px,1fr)_auto]'
              >
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='truncate text-sm font-semibold'>
                      {pool.name}
                    </span>
                    <StatusBadge
                      label={badge.label}
                      variant={badge.variant}
                      copyable={false}
                    />
                  </div>
                  <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 text-xs tabular-nums'>
                    <code className='font-mono'>{pool.claim_code}</code>
                    <span>
                      {t('{{count}} claimed', { count: pool.claim_count })}
                    </span>
                    {pool.models && (
                      <span className='truncate'>{pool.models}</span>
                    )}
                  </div>
                </div>

                <div className='space-y-1'>
                  <div className='flex items-center justify-between text-xs tabular-nums'>
                    <span className='font-medium'>
                      {formatQuotaWithCurrency(remaining)} {t('remaining')}
                    </span>
                    <span className='text-muted-foreground'>
                      / {formatQuotaWithCurrency(pool.total_budget)}
                    </span>
                  </div>
                  <GraduatedMeter
                    percent={usedPct}
                    tone={
                      pool.status === POINT_POOL_STATUS.CLOSED
                        ? 'neutral'
                        : 'primary'
                    }
                    aria-label={pool.name}
                  />
                </div>

                <CopyButton
                  value={buildClaimUrl(pool.claim_code)}
                  variant='outline'
                  size='sm'
                  className='h-8 px-2.5 text-xs'
                  tooltip={t('Copy claim link')}
                  successTooltip={t('Claim link copied!')}
                >
                  <span className='ml-1'>{t('Copy Link')}</span>
                </CopyButton>
              </div>
            )
          })}
        </div>
      )
    }
    return (
      <p className='text-muted-foreground py-6 text-center text-sm'>
        {t('No point pools overlap this date range.')}
      </p>
    )
  }

  return (
    <section className='bg-card overflow-hidden rounded-xl border'>
      {/* Filter Toolbar */}
      <div className='border-border space-y-3 border-b p-4 sm:p-5'>
        <div className='flex flex-wrap items-baseline justify-between gap-2'>
          <div>
            <h3 className='text-base font-semibold tracking-tight'>
              {t('Period Usage & Point Pool Analytics')}
            </h3>
            <p className='text-muted-foreground text-xs'>
              {scope === 'teacher'
                ? t(
                    'Scoped strictly to your own point pools and students who claimed them.'
                  )
                : t(
                    'All figures below apply the selected date range, point pool, and user filters.'
                  )}
            </p>
          </div>
          <div className='flex items-center gap-1.5'>
            {[
              { label: t('Today'), days: 1 },
              { label: t('7 Days'), days: 7 },
              { label: t('30 Days'), days: 30 },
            ].map((preset) => (
              <button
                key={preset.days}
                type='button'
                onClick={() => applyQuickDays(preset.days)}
                className={cn(
                  'border-border hover:bg-muted rounded-md border px-2.5 py-1 text-xs font-medium transition-colors'
                )}
              >
                {preset.label}
              </button>
            ))}
          </div>
        </div>

        <div className='grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_auto_auto_auto]'>
          <select
            aria-label={t('Filter by point pool')}
            value={draftPoolId}
            onChange={(e) => {
              setDraftPoolId(e.target.value)
              setDraftUserId('0')
            }}
            className='border-input bg-background text-foreground focus-visible:ring-ring h-9 rounded-md border px-3 text-sm focus-visible:ring-2 focus-visible:outline-none'
          >
            <option value='0'>{t('All Point Pools')}</option>
            {(data?.pool_options ?? []).map((pool) => (
              <option key={pool.id} value={String(pool.id)}>
                {pool.name} ({pool.claim_code})
              </option>
            ))}
          </select>

          <select
            aria-label={t('Filter by user')}
            value={draftUserId}
            onChange={(e) => setDraftUserId(e.target.value)}
            className='border-input bg-background text-foreground focus-visible:ring-ring h-9 rounded-md border px-3 text-sm focus-visible:ring-2 focus-visible:outline-none'
          >
            <option value='0'>{t('All Users')}</option>
            {(data?.user_options ?? []).map((u) => (
              <option key={u.user_id} value={String(u.user_id)}>
                {u.username}
              </option>
            ))}
          </select>

          <Input
            type='date'
            aria-label={t('Start Date')}
            value={draftStart}
            onChange={(e) => setDraftStart(e.target.value)}
            className='h-9 tabular-nums'
          />

          <Input
            type='date'
            aria-label={t('End Date')}
            value={draftEnd}
            onChange={(e) => setDraftEnd(e.target.value)}
            className='h-9 tabular-nums'
          />

          <div className='flex items-center gap-2'>
            <Button size='sm' className='h-9 flex-1 sm:flex-none' onClick={handleApply}>
              <Search className='size-3.5' data-icon='inline-start' />
              {t('Apply')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              className='h-9'
              onClick={handleReset}
            >
              <RotateCcw className='size-3.5' data-icon='inline-start' />
              {t('Reset')}
            </Button>
          </div>
        </div>
      </div>

      {/* 3-Band Period Metric Strip (unified flat border grid, zero nested cards) */}
      <div className='border-border divide-border grid grid-cols-1 divide-y border-b md:grid-cols-3 md:divide-x md:divide-y-0'>
        {/* Band 1: Token Usage */}
        <div className='space-y-3 p-5'>
          <div className='text-muted-foreground text-xs font-semibold'>
            {t('Token Volume')}
          </div>
          {analyticsQuery.isPending ? (
            <div className='space-y-2'>
              <Skeleton className='h-6 w-32' />
              <Skeleton className='h-4 w-44' />
            </div>
          ) : (
            <div className='space-y-2 text-sm tabular-nums'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>{t('Input Tokens')}</span>
                <span
                  className='font-semibold'
                  title={formatNumber(data?.prompt_tokens ?? 0, locale)}
                >
                  {formatCompactTokens(data?.prompt_tokens ?? 0, locale)}
                </span>
              </div>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>{t('Output Tokens')}</span>
                <span
                  className='font-semibold'
                  title={formatNumber(data?.completion_tokens ?? 0, locale)}
                >
                  {formatCompactTokens(data?.completion_tokens ?? 0, locale)}
                </span>
              </div>
              <div className='border-border flex items-center justify-between border-t pt-2'>
                <span className='font-medium'>{t('Total Tokens')}</span>
                <span
                  className='text-primary text-lg font-bold'
                  title={formatNumber(data?.total_tokens ?? 0, locale)}
                >
                  {formatCompactTokens(data?.total_tokens ?? 0, locale)}
                </span>
              </div>
            </div>
          )}
        </div>

        {/* Band 2: API Calls */}
        <div className='space-y-3 p-5'>
          <div className='text-muted-foreground text-xs font-semibold'>
            {t('API Call Volume')}
          </div>
          {analyticsQuery.isPending ? (
            <div className='space-y-2'>
              <Skeleton className='h-6 w-28' />
              <Skeleton className='h-4 w-40' />
            </div>
          ) : (
            <div className='space-y-2 text-sm tabular-nums'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>{t('Succeeded')}</span>
                <span className='text-success font-semibold'>
                  {formatNumber(data?.success_requests ?? 0, locale)}
                </span>
              </div>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>{t('Failed')}</span>
                <span className='text-destructive font-semibold'>
                  {formatNumber(data?.error_requests ?? 0, locale)}
                </span>
              </div>
              <div className='border-border flex items-center justify-between border-t pt-2'>
                <span className='font-medium'>{t('Total Requests')}</span>
                <span className='text-lg font-bold'>
                  {formatNumber(data?.total_requests ?? 0, locale)}
                </span>
              </div>
            </div>
          )}
        </div>

        {/* Band 3: Period Quota Spend */}
        <div className='space-y-3 bg-[var(--campus-stub-bg)] p-5'>
          <div className='text-muted-foreground text-xs font-semibold'>
            {t('Period Quota Consumption')}
          </div>
          {analyticsQuery.isPending ? (
            <div className='space-y-2'>
              <Skeleton className='h-7 w-28' />
              <Skeleton className='h-4 w-44' />
            </div>
          ) : (
            <div className='space-y-2 text-sm tabular-nums'>
              <div className='text-primary text-2xl font-bold tracking-tight'>
                {formatQuotaWithCurrency(data?.consumed_quota ?? 0)}
              </div>
              <div className='text-muted-foreground flex items-center justify-between text-xs'>
                <span>{t('Active users in period')}</span>
                <span className='text-foreground font-semibold'>
                  {formatNumber(data?.active_users ?? 0, locale)}
                </span>
              </div>
              <div className='text-muted-foreground flex items-center justify-between text-xs'>
                <span>{t('Selected range')}</span>
                <span>
                  {applied.startDate} → {applied.endDate}
                </span>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Period Point Pools List */}
      <div className='p-4 sm:p-5'>
        <div className='mb-3 flex flex-wrap items-baseline justify-between gap-2'>
          <h4 className='text-sm font-semibold'>
            {t('Point Pools in Selected Period')}
          </h4>
          <span className='text-muted-foreground text-xs'>
            {t('Showing pools whose lifecycle overlaps the selected date range.')}
          </span>
        </div>

        {renderPeriodPools()}
      </div>
    </section>
  )
}
