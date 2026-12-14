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
import { Link } from '@tanstack/react-router'
import { Ticket, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getSchoolLedger } from '@/features/point-pools/api'
import { PoolAnalyticsPanel } from '@/features/point-pools/components/pool-analytics-panel'
import { formatQuotaWithCurrency } from '@/lib/currency'

/**
 * Admin-only school-wide quota equation ledger + period point-pool analytics.
 * Never mounted for Student or Teacher accounts.
 */
export function SchoolLedgerCard() {
  const { t } = useTranslation()

  const ledgerQuery = useQuery({
    queryKey: ['school-ledger'],
    queryFn: getSchoolLedger,
    staleTime: 30 * 1000,
  })

  const data = ledgerQuery.data
  const totalAvailable = data
    ? data.total_user_quota + data.total_pool_unclaimed
    : 0

  return (
    <div className='space-y-4'>
      {/* 5-Column Balance Equation Ledger */}
      <section className='bg-card overflow-hidden rounded-xl border'>
        <div className='border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4'>
          <div>
            <h3 className='text-base font-semibold tracking-tight'>
              {t('School Quota Ledger')}
            </h3>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Real-time overview of user balances, unclaimed pools, and cumulative usage across the campus.'
              )}
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button variant='outline' size='sm' render={<Link to='/users' />}>
              <Users className='size-3.5' data-icon='inline-start' />
              {t('Manage Users & Teachers')}
            </Button>
            <Button size='sm' render={<Link to='/pools' />}>
              <Ticket className='size-3.5' data-icon='inline-start' />
              {t('Point Pools')}
            </Button>
          </div>
        </div>

        <div className='divide-border grid grid-cols-1 divide-y sm:grid-cols-2 sm:divide-x lg:grid-cols-[1fr_auto_1fr_auto_1fr_auto_1fr_auto_1fr] lg:divide-x-0 lg:divide-y-0'>
          {/* 1. User Balances */}
          <div className='p-4 sm:p-5'>
            <div className='text-muted-foreground text-xs'>
              {t('User Balances')}
            </div>
            {ledgerQuery.isPending ? (
              <Skeleton className='mt-2 h-7 w-24' />
            ) : (
              <div className='text-success mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                {data ? formatQuotaWithCurrency(data.total_user_quota) : '—'}
              </div>
            )}
            <div className='text-muted-foreground mt-1 text-xs tabular-nums'>
              {data
                ? t('{{teachers}} teachers · {{students}} students', {
                    teachers: data.teacher_count,
                    students: data.student_count,
                  })
                : ''}
            </div>
          </div>

          <div
            aria-hidden='true'
            className='text-muted-foreground hidden items-center justify-center px-1 text-lg font-semibold lg:flex'
          >
            +
          </div>

          {/* 2. Unclaimed Pools */}
          <div className='p-4 sm:p-5'>
            <div className='text-muted-foreground text-xs'>
              {t('Unclaimed Pools')}
            </div>
            {ledgerQuery.isPending ? (
              <Skeleton className='mt-2 h-7 w-24' />
            ) : (
              <div className='mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                {data
                  ? formatQuotaWithCurrency(data.total_pool_unclaimed)
                  : '—'}
              </div>
            )}
            <div className='text-muted-foreground mt-1 text-xs tabular-nums'>
              {data
                ? t('{{active}} active · {{paused}} paused', {
                    active: data.active_pool_count,
                    paused: data.paused_pool_count,
                  })
                : ''}
            </div>
          </div>

          <div
            aria-hidden='true'
            className='text-muted-foreground hidden items-center justify-center px-1 text-lg font-semibold lg:flex'
          >
            =
          </div>

          {/* 3. Total Active Available */}
          <div className='bg-[var(--campus-stub-bg)] p-4 sm:p-5'>
            <div className='text-muted-foreground text-xs'>
              {t('Current Available Total')}
            </div>
            {ledgerQuery.isPending ? (
              <Skeleton className='mt-2 h-7 w-28' />
            ) : (
              <div className='text-primary mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                {data ? formatQuotaWithCurrency(totalAvailable) : '—'}
              </div>
            )}
            <div className='text-muted-foreground mt-1 text-xs'>
              {t('Accounts + open pools')}
            </div>
          </div>

          <div
            aria-hidden='true'
            className='border-border hidden border-l border-dashed lg:block'
          />

          {/* 4. Cumulative Used */}
          <div className='p-4 sm:p-5'>
            <div className='text-muted-foreground text-xs'>
              {t('Cumulative Used')}
            </div>
            {ledgerQuery.isPending ? (
              <Skeleton className='mt-2 h-7 w-24' />
            ) : (
              <div className='text-warning mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                {data ? formatQuotaWithCurrency(data.total_user_used) : '—'}
              </div>
            )}
            <div className='text-muted-foreground mt-1 text-xs'>
              {t('Total model consumption')}
            </div>
          </div>

          <div
            aria-hidden='true'
            className='border-border hidden border-l lg:block'
          />

          {/* 5. Closed Pool Reclaimed */}
          <div className='p-4 sm:p-5'>
            <div className='text-muted-foreground text-xs'>
              {t('Closed Pool Reclaimed')}
            </div>
            {ledgerQuery.isPending ? (
              <Skeleton className='mt-2 h-7 w-24' />
            ) : (
              <div className='mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                {data ? formatQuotaWithCurrency(data.total_reclaimed) : '—'}
              </div>
            )}
            <div className='text-muted-foreground mt-1 text-xs'>
              {t('Unclaimed budget returned')}
            </div>
          </div>
        </div>
      </section>

      {/* Period Filter + Token & API Call Analytics + Overlapping Pools */}
      <PoolAnalyticsPanel scope='admin' />
    </div>
  )
}
