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
import {
  BarChart3,
  Clock,
  Pause,
  Play,
  Plus,
  Ticket,
  Users,
  XCircle,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import {
  buildClaimUrl,
  formatClaimWindowRange,
  listPointPools,
  refreshAuthUser,
  updatePointPoolStatus,
} from './api'
import { CreatePoolSheet } from './components/create-pool-sheet'
import { GraduatedMeter } from './components/graduated-meter'
import { PoolAnalyticsPanel } from './components/pool-analytics-panel'
import { PoolClaimsDialog } from './components/pool-claims-dialog'
import {
  POINT_POOL_STATUS,
  type PointPool,
  type PointPoolStatus,
} from './types'

type StatusFilter = 'all' | 'active' | 'paused' | 'closed'
type WorkspaceTab = 'manage' | 'analytics'

const DAY_LABELS: Record<string, string> = {
  '0': 'Sun',
  '1': 'Mon',
  '2': 'Tue',
  '3': 'Wed',
  '4': 'Thu',
  '5': 'Fri',
  '6': 'Sat',
}

export function PointPoolsPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const user = useAuthStore((s) => s.auth.user)
  const isAdmin = Boolean(user && user.role >= ROLE.ADMIN)

  const [workspaceTab, setWorkspaceTab] = useState<WorkspaceTab>('manage')
  const [filter, setFilter] = useState<StatusFilter>('all')
  const [createOpen, setCreateOpen] = useState(false)
  const [claimsPool, setClaimsPool] = useState<PointPool | null>(null)
  const [closeTarget, setCloseTarget] = useState<PointPool | null>(null)
  const [busyPoolId, setBusyPoolId] = useState<number | null>(null)

  const poolsQuery = useQuery({
    queryKey: ['point-pools'],
    queryFn: () => listPointPools(false),
    staleTime: 15 * 1000,
  })

  const pools = useMemo(() => poolsQuery.data ?? [], [poolsQuery.data])

  const filteredPools = useMemo(() => {
    if (filter === 'all') return pools
    const statusMap: Record<Exclude<StatusFilter, 'all'>, PointPoolStatus> = {
      active: POINT_POOL_STATUS.ACTIVE,
      paused: POINT_POOL_STATUS.PAUSED,
      closed: POINT_POOL_STATUS.CLOSED,
    }
    return pools.filter((pool) => pool.status === statusMap[filter])
  }, [pools, filter])

  const summary = useMemo(() => {
    let activeCount = 0
    let remainingBudget = 0
    let claimedTotal = 0
    for (const p of pools) {
      if (p.status === POINT_POOL_STATUS.ACTIVE) activeCount++
      if (p.status !== POINT_POOL_STATUS.CLOSED) {
        remainingBudget += Math.max(0, p.total_budget - p.used_budget)
      }
      claimedTotal += p.used_budget
    }
    return { activeCount, remainingBudget, claimedTotal }
  }, [pools])

  const handleStatusChange = async (
    pool: PointPool,
    nextStatus: PointPoolStatus
  ) => {
    setBusyPoolId(pool.id)
    try {
      const result = await updatePointPoolStatus(pool.id, nextStatus)
      await queryClient.invalidateQueries({ queryKey: ['point-pools'] })
      await queryClient.invalidateQueries({ queryKey: ['school-ledger'] })
      await queryClient.invalidateQueries({
        queryKey: ['point-pool-analytics'],
      })
      if (nextStatus === POINT_POOL_STATUS.CLOSED) {
        await refreshAuthUser()
        if (result.refunded > 0) {
          toast.success(
            t('Point pool closed. Refunded {{amount}} to creator balance.', {
              amount: formatQuotaWithCurrency(result.refunded),
            })
          )
        } else {
          toast.success(t('Point pool closed'))
        }
      } else if (nextStatus === POINT_POOL_STATUS.PAUSED) {
        toast.success(t('Point pool paused'))
      } else {
        toast.success(t('Point pool resumed'))
      }
    } catch (error) {
      handleServerError(error, t('Failed to update point pool status'))
    } finally {
      setBusyPoolId(null)
      setCloseTarget(null)
    }
  }

  const formatSchedule = (pool: PointPool) => {
    if (!pool.schedule_enabled) return t('Always open')
    if (pool.schedule_start_at > 0 && pool.schedule_end_at > 0) {
      return formatClaimWindowRange(
        pool.schedule_start_at,
        pool.schedule_end_at,
        locale
      )
    }
    const days = pool.schedule_days
      .split(',')
      .map((d) => DAY_LABELS[d.trim()])
      .filter(Boolean)
      .map((k) => t(k))
      .join(' / ')
    return `${days} ${pool.schedule_start}–${pool.schedule_end}`
  }

  const getPoolStatusBadge = (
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

  const getPoolMeterTone = (
    isClosed: boolean,
    usedPct: number
  ): 'neutral' | 'warning' | 'primary' => {
    if (isClosed) return 'neutral'
    if (usedPct >= 85) return 'warning'
    return 'primary'
  }

  const getCloseDialogDesc = (): string => {
    if (!closeTarget) return ''
    if (closeTarget.creator_role < ROLE.ADMIN) {
      if (closeTarget.reclaim_claimed_on_close) {
        return t(
          'Closing "{{name}}" stops any further claims and returns all unused points to the teacher account — both the budget no one claimed and whatever students claimed but have not spent.',
          { name: closeTarget.name }
        )
      }
      return t(
        'Closing "{{name}}" stops any further claims and refunds the budget no one claimed. Points students already claimed stay with them.',
        { name: closeTarget.name }
      )
    }
    return t(
      'Closing "{{name}}" permanently stops any further student claims from this pool.',
      { name: closeTarget.name }
    )
  }

  const renderPoolList = () => {
    if (poolsQuery.isPending) {
      return (
        <div className='bg-card text-muted-foreground rounded-xl border p-10 text-center text-sm'>
          {t('Loading...')}
        </div>
      )
    }
    if (filteredPools.length === 0) {
      return (
        <div className='bg-card flex flex-col items-center justify-center gap-3 rounded-xl border p-12 text-center'>
          <div className='bg-secondary text-primary flex size-12 items-center justify-center rounded-full'>
            <Ticket className='size-6' />
          </div>
          <div className='space-y-1'>
            <h3 className='text-base font-semibold'>
              {t('No point pools yet')}
            </h3>
            <p className='text-muted-foreground max-w-md text-sm'>
              {t(
                'Create a class point pool to generate a shareable link or claim code for students.'
              )}
            </p>
          </div>
          <Button size='sm' onClick={() => setCreateOpen(true)}>
            <Plus className='size-4' data-icon='inline-start' />
            {t('Create Point Pool')}
          </Button>
        </div>
      )
    }
    return (
      <div className='space-y-3'>
        {filteredPools.map((pool) => {
          const remaining = Math.max(0, pool.total_budget - pool.used_budget)
          const usedPct =
            pool.total_budget > 0
              ? (pool.used_budget / pool.total_budget) * 100
              : 0
          const totalSeats =
            pool.per_user_quota > 0
              ? Math.floor(pool.total_budget / pool.per_user_quota)
              : 0
          const claimUrl = buildClaimUrl(pool.claim_code)
          const isClosed = pool.status === POINT_POOL_STATUS.CLOSED
          const isPaused = pool.status === POINT_POOL_STATUS.PAUSED
          const statusBadge = getPoolStatusBadge(pool)

          return (
            <article
              key={pool.id}
              className='bg-card grid overflow-hidden rounded-xl border lg:grid-cols-[minmax(0,1fr)_300px]'
            >
              <div className='flex flex-col justify-between gap-4 p-5'>
                <div className='flex flex-wrap items-start justify-between gap-2'>
                  <div className='min-w-0 space-y-1'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <h3 className='truncate text-base font-semibold tracking-tight'>
                        {pool.name}
                      </h3>
                      <StatusBadge
                        label={statusBadge.label}
                        variant={statusBadge.variant}
                        copyable={false}
                      />
                      {isAdmin && pool.creator_name && (
                        <span className='text-muted-foreground text-xs'>
                          · {pool.creator_name}
                        </span>
                      )}
                    </div>
                    <div className='text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 text-xs'>
                      <span className='inline-flex items-center gap-1'>
                        <Clock className='size-3.5' />
                        {formatSchedule(pool)}
                      </span>
                      {pool.expires_at > 0 && (
                        <span className='tabular-nums'>
                          {t('Expires {{date}}', {
                            date: new Date(
                              pool.expires_at * 1000
                            ).toLocaleString(locale),
                          })}
                        </span>
                      )}
                      {pool.models && (
                        <span className='truncate'>
                          {t('Models')}: {pool.models}
                        </span>
                      )}
                    </div>
                  </div>

                  <div className='text-right tabular-nums'>
                    <div className='text-lg font-bold tracking-tight'>
                      {formatQuotaWithCurrency(remaining)}
                      <span className='text-muted-foreground ml-1 text-xs font-normal'>
                        / {formatQuotaWithCurrency(pool.total_budget)}
                      </span>
                    </div>
                    <div className='text-muted-foreground text-xs'>
                      {t('{{amount}} per student', {
                        amount: formatQuotaWithCurrency(pool.per_user_quota),
                      })}
                    </div>
                  </div>
                </div>

                <div className='space-y-1.5'>
                  <GraduatedMeter
                    percent={usedPct}
                    tone={getPoolMeterTone(isClosed, usedPct)}
                    aria-label={pool.name}
                  />
                  <div className='text-muted-foreground flex items-center justify-between text-xs tabular-nums'>
                    <span>
                      {t('Claimed {{claimed}} of {{seats}} seats', {
                        claimed: pool.claim_count,
                        seats: totalSeats,
                      })}
                    </span>
                    <span>{Math.round(usedPct)}%</span>
                  </div>
                </div>
              </div>

              <div className='flex flex-col justify-between gap-3 border-t border-dashed border-[var(--campus-border-dashed)] bg-[var(--campus-stub-bg)] p-5 lg:border-t-0 lg:border-l'>
                <div className='space-y-1.5'>
                  <div className='text-muted-foreground text-xs font-medium'>
                    {t('Claim Code')}
                  </div>
                  <div className='bg-card flex items-center justify-between gap-2 rounded-lg border px-3 py-1.5'>
                    <code className='truncate font-mono text-sm font-semibold'>
                      {pool.claim_code}
                    </code>
                    <CopyButton
                      value={claimUrl}
                      variant='ghost'
                      size='sm'
                      className='h-7 px-2 text-xs'
                      tooltip={t('Copy claim link')}
                      successTooltip={t('Claim link copied!')}
                    >
                      <span className='ml-1'>{t('Copy Link')}</span>
                    </CopyButton>
                  </div>
                </div>

                <div className='flex flex-wrap items-center gap-2'>
                  <Button
                    variant='outline'
                    size='sm'
                    className='flex-1'
                    onClick={() => setClaimsPool(pool)}
                  >
                    <Users className='size-3.5' data-icon='inline-start' />
                    {t('Claims ({{count}})', { count: pool.claim_count })}
                  </Button>

                  {!isClosed && (
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={busyPoolId === pool.id}
                      onClick={() =>
                        handleStatusChange(
                          pool,
                          isPaused
                            ? POINT_POOL_STATUS.ACTIVE
                            : POINT_POOL_STATUS.PAUSED
                        )
                      }
                    >
                      {isPaused ? (
                        <>
                          <Play
                            className='size-3.5'
                            data-icon='inline-start'
                          />
                          {t('Resume')}
                        </>
                      ) : (
                        <>
                          <Pause
                            className='size-3.5'
                            data-icon='inline-start'
                          />
                          {t('Pause')}
                        </>
                      )}
                    </Button>
                  )}

                  {!isClosed && (
                    <Button
                      variant='ghost'
                      size='sm'
                      className='text-destructive hover:text-destructive'
                      disabled={busyPoolId === pool.id}
                      onClick={() => setCloseTarget(pool)}
                    >
                      <XCircle
                        className='size-3.5'
                        data-icon='inline-start'
                      />
                      {t('Close')}
                    </Button>
                  )}
                </div>
              </div>
            </article>
          )
        })}
      </div>
    )
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Point Pools')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button size='sm' onClick={() => setCreateOpen(true)}>
            <Plus className='size-4' data-icon='inline-start' />
            {t('Create Point Pool')}
          </Button>
        </SectionPageLayout.Actions>

        <SectionPageLayout.Content>
          <div className='space-y-5'>
            {/* Unified 3-column summary strip (single hairline surface, zero nested cards) */}
            <div className='bg-card divide-border grid grid-cols-1 divide-y overflow-hidden rounded-xl border sm:grid-cols-3 sm:divide-x sm:divide-y-0'>
              <div className='p-4 sm:p-5'>
                <div className='text-muted-foreground text-xs font-medium'>
                  {isAdmin
                    ? t('Active School Pools')
                    : t('My Available Personal Balance')}
                </div>
                <div className='mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                  {isAdmin
                    ? summary.activeCount
                    : formatQuotaWithCurrency(Number(user?.quota ?? 0))}
                </div>
                <div className='text-muted-foreground mt-1 text-xs'>
                  {isAdmin
                    ? t('Total {{count}} pools created', {
                        count: pools.length,
                      })
                    : t('Creating a pool allocates from this balance')}
                </div>
              </div>

              <div className='p-4 sm:p-5'>
                <div className='text-muted-foreground text-xs font-medium'>
                  {t('Unclaimed Pool Budget')}
                </div>
                <div className='mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                  {formatQuotaWithCurrency(summary.remainingBudget)}
                </div>
                <div className='text-muted-foreground mt-1 text-xs'>
                  {t('Across active and paused pools')}
                </div>
              </div>

              <div className='p-4 sm:p-5'>
                <div className='text-muted-foreground text-xs font-medium'>
                  {t('Claimed by Students')}
                </div>
                <div className='text-success mt-1.5 text-2xl font-bold tracking-tight tabular-nums'>
                  {formatQuotaWithCurrency(summary.claimedTotal)}
                </div>
                <div className='text-muted-foreground mt-1 text-xs'>
                  {t('Credited directly to student accounts')}
                </div>
              </div>
            </div>

            {/* Workspace mode switch: Pool Management vs Usage Analytics */}
            <div className='flex flex-wrap items-center justify-between gap-3'>
              <Tabs
                value={workspaceTab}
                onValueChange={(v) => setWorkspaceTab(v as WorkspaceTab)}
              >
                <TabsList>
                  <TabsTrigger value='manage'>
                    <Ticket className='mr-1.5 size-3.5' />
                    {t('Point Pool Management')}
                  </TabsTrigger>
                  <TabsTrigger value='analytics'>
                    <BarChart3 className='mr-1.5 size-3.5' />
                    {t('Usage & Token Analytics')}
                  </TabsTrigger>
                </TabsList>
              </Tabs>

              {workspaceTab === 'manage' && (
                <Tabs
                  value={filter}
                  onValueChange={(v) => setFilter(v as StatusFilter)}
                >
                  <TabsList>
                    <TabsTrigger value='all'>{t('All')}</TabsTrigger>
                    <TabsTrigger value='active'>{t('Active')}</TabsTrigger>
                    <TabsTrigger value='paused'>{t('Paused')}</TabsTrigger>
                    <TabsTrigger value='closed'>{t('Closed')}</TabsTrigger>
                  </TabsList>
                </Tabs>
              )}
            </div>

            {workspaceTab === 'manage' ? (
              renderPoolList()
            ) : (
              <PoolAnalyticsPanel scope={isAdmin ? 'admin' : 'teacher'} />
            )}
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <CreatePoolSheet
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={() => {
          void queryClient.invalidateQueries({ queryKey: ['point-pools'] })
          void queryClient.invalidateQueries({ queryKey: ['school-ledger'] })
          void queryClient.invalidateQueries({
            queryKey: ['point-pool-analytics'],
          })
        }}
      />

      <PoolClaimsDialog
        pool={claimsPool}
        open={Boolean(claimsPool)}
        onOpenChange={(open) => {
          if (!open) setClaimsPool(null)
        }}
      />

      <ConfirmDialog
        open={Boolean(closeTarget)}
        onOpenChange={(open) => {
          if (!open) setCloseTarget(null)
        }}
        title={t('Close Point Pool?')}
        desc={getCloseDialogDesc()}
        confirmText={t('Close Pool')}
        destructive
        isLoading={busyPoolId !== null}
        handleConfirm={() => {
          if (closeTarget) {
            void handleStatusChange(closeTarget, POINT_POOL_STATUS.CLOSED)
          }
        }}
      />
    </>
  )
}
