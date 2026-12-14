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
  Download,
  KeyRound,
  Laptop,
  Layers,
  Ticket,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getUserQuotaDates } from '@/features/dashboard/api'
import {
  CINDY_DEVICE_PREFIX,
  activeCindyDevices,
  buildDailyUsage,
} from '@/features/dashboard/lib/teacher-overview'
import { getApiKeys } from '@/features/keys/api'
import {
  claimPointPool,
  listMyPointPoolClaims,
  refreshAuthUser,
} from '@/features/point-pools/api'
import { GraduatedMeter } from '@/features/point-pools/components/graduated-meter'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

const DAY_SECONDS = 24 * 3600

type CindyPluginInfo = {
  available: boolean
  filename?: string
  version?: string
  name?: string
}

function extractClaimCode(raw: string): string {
  const trimmed = raw.trim()
  const match = trimmed.match(/\/claim\/([A-Za-z0-9_-]+)/)
  return match ? match[1] : trimmed
}

/**
 * Campus Pass personal overview for Students (role 1) and Teachers (role 5).
 * Displays personal USD balance, graduated quota meter, dual connection paths
 * (Cindy one-click authorization + self-service personal API keys), quick
 * point-pool claiming, available models, authorized devices, and 7-day usage.
 * Teachers never see school-wide ledger totals here.
 */
export function TeacherOverview() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.auth.user)
  const isTeacher = Boolean(user && user.role >= ROLE.TEACHER)

  const remain = Number(user?.quota ?? 0)
  const used = Number(user?.used_quota ?? 0)
  const requests = Number(user?.request_count ?? 0)
  const total = remain + used
  const remainPct = total > 0 ? (remain / total) * 100 : 0

  const [claimInput, setClaimInput] = useState('')
  const [claiming, setClaiming] = useState(false)

  const range = useMemo(() => {
    const now = new Date()
    const start = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6)
    return {
      now,
      start_timestamp: Math.floor(start.getTime() / 1000),
      end_timestamp: Math.floor(now.getTime() / 1000),
    }
  }, [])

  const userGroup = user?.group ?? ''
  const modelsQuery = useQuery({
    queryKey: ['teacher-overview', 'models', userGroup],
    queryFn: async () => {
      const res = await api.get<{
        success: boolean
        message?: string
        data?: string[]
      }>('/api/user/models', {
        params: userGroup ? { group: userGroup } : undefined,
      })
      return requireServerSuccess(res.data).data ?? []
    },
    staleTime: 60 * 1000,
  })

  const devicesQuery = useQuery({
    queryKey: ['teacher-overview', 'cindy-devices'],
    queryFn: async () =>
      requireServerSuccess(await getApiKeys({ p: 1, size: 100 })).data?.items ??
      [],
    staleTime: 30 * 1000,
  })

  const pluginQuery = useQuery({
    queryKey: ['teacher-overview', 'cindy-plugin'],
    queryFn: async () => {
      const res = await api.get<{
        success: boolean
        message?: string
        data?: CindyPluginInfo
      }>('/api/cindy/plugin/info')
      return requireServerSuccess(res.data).data ?? { available: false }
    },
    staleTime: 5 * 60 * 1000,
  })

  const usageQuery = useQuery({
    queryKey: ['teacher-overview', 'usage', range.start_timestamp],
    queryFn: async () =>
      requireServerSuccess(
        await getUserQuotaDates({
          start_timestamp: range.start_timestamp,
          end_timestamp: range.end_timestamp,
          default_time: 'hour',
        })
      ).data ?? [],
    staleTime: 60 * 1000,
  })

  const myClaimsQuery = useQuery({
    queryKey: ['my-point-pool-claims'],
    queryFn: listMyPointPoolClaims,
    staleTime: 30 * 1000,
  })

  const plugin = pluginQuery.data?.available ? pluginQuery.data : null
  const cindySteps = plugin
    ? [
        t("Download and install this school's Cindy plugin"),
        t(
          'In Cindy, open Settings → Model providers, choose {{name}} and sign in',
          { name: plugin.name }
        ),
        t('Authorize in the browser, then pick a model in Cindy'),
      ]
    : [
        t('In Cindy, click “Sign in to school platform”'),
        t('Your browser opens this site; sign in and click “Authorize”'),
        t('Return to Cindy and pick a model to start'),
      ]

  const daily = useMemo(
    () => buildDailyUsage(usageQuery.data ?? [], range.now),
    [usageQuery.data, range.now]
  )
  const devices = useMemo(
    () =>
      activeCindyDevices(
        devicesQuery.data ?? [],
        Math.floor(Date.now() / 1000)
      ),
    [devicesQuery.data]
  )
  const weekTotal = daily.reduce((sum, day) => sum + day.quota, 0)
  const peak = Math.max(...daily.map((day) => day.quota), 0)
  const myClaims = myClaimsQuery.data ?? []

  const handleQuickClaim = async (e: React.FormEvent) => {
    e.preventDefault()
    const code = extractClaimCode(claimInput)
    if (!code) {
      toast.error(t('Please enter a claim code or link'))
      return
    }
    setClaiming(true)
    try {
      const res = await claimPointPool(code)
      await refreshAuthUser()
      await queryClient.invalidateQueries({
        queryKey: ['my-point-pool-claims'],
      })
      setClaimInput('')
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

  const meterTone: 'danger' | 'warning' | 'primary' = (() => {
    if (remain <= 0) return 'danger'
    if (remainPct < 15) return 'warning'
    return 'primary'
  })()

  const renderModelsList = () => {
    if (modelsQuery.isPending) {
      return <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
    }
    if (modelsQuery.data && modelsQuery.data.length > 0) {
      return (
        <ul className='divide-y text-sm'>
          {modelsQuery.data.slice(0, 8).map((model) => (
            <li
              key={model}
              className='flex items-center justify-between gap-2 py-2'
            >
              <span className='truncate font-medium'>{model}</span>
              <span className='text-success shrink-0 text-xs font-medium'>
                {t('Available')}
              </span>
            </li>
          ))}
        </ul>
      )
    }
    return (
      <p className='text-muted-foreground text-sm leading-relaxed'>
        {t(
          'No models are available yet. Please contact your school IT office.'
        )}
      </p>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Overview')}</SectionPageLayout.Title>
      {isTeacher && (
        <SectionPageLayout.Actions>
          <Button size='sm' render={<Link to='/pools' />}>
            <Ticket className='size-4' data-icon='inline-start' />
            {t('Manage My Point Pools')}
          </Button>
        </SectionPageLayout.Actions>
      )}
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          {/* Campus Pass Hero Surface: Personal Balance + Ticket-Stub Connection Guide */}
          <section className='bg-card grid overflow-hidden rounded-xl border lg:grid-cols-[minmax(0,1fr)_360px]'>
            <div className='flex flex-col justify-between gap-6 p-6 sm:p-7'>
              <div className='space-y-3'>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <h2 className='text-base font-semibold tracking-tight'>
                    {t('My AI Quota Balance')}
                  </h2>
                  <StatusBadge
                    label={
                      isTeacher ? t('Teacher / Manager') : t('Student / Staff')
                    }
                    variant={isTeacher ? 'info' : 'neutral'}
                    copyable={false}
                  />
                </div>

                <div className='flex flex-wrap items-baseline gap-x-3 gap-y-1'>
                  <span className='text-4xl font-bold tracking-tight tabular-nums sm:text-5xl'>
                    {formatQuotaWithCurrency(remain)}
                  </span>
                  <span className='text-muted-foreground text-sm'>
                    {t('remaining')}
                  </span>
                </div>

                <div className='space-y-2 pt-1'>
                  <GraduatedMeter
                    percent={remainPct}
                    tone={meterTone}
                    aria-label={t('Remaining quota ratio')}
                  />
                  <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-x-6 gap-y-1 text-xs tabular-nums'>
                    <span>
                      {t('Used')}:{' '}
                      <strong className='text-foreground font-semibold'>
                        {formatQuotaWithCurrency(used)}
                      </strong>
                    </span>
                    <span>
                      {t('Total requests')}:{' '}
                      <strong className='text-foreground font-semibold'>
                        {formatNumber(requests, locale)}
                      </strong>
                    </span>
                  </div>
                </div>
              </div>

              {/* Inline quick claim point pool bar */}
              <form
                onSubmit={handleQuickClaim}
                className='border-border flex flex-col gap-2 border-t pt-4 sm:flex-row sm:items-center'
              >
                <div className='flex flex-1 items-center gap-2'>
                  <Ticket className='text-primary size-4 shrink-0' />
                  <Input
                    value={claimInput}
                    onChange={(e) => setClaimInput(e.target.value)}
                    placeholder={t('Enter class claim code or paste link...')}
                    className='bg-background h-9 text-sm'
                    aria-label={t('Claim Code')}
                  />
                </div>
                <Button
                  type='submit'
                  size='sm'
                  className='h-9 shrink-0'
                  disabled={claiming}
                >
                  {claiming ? t('Claiming...') : t('Claim Quota')}
                </Button>
              </form>
            </div>

            {/* Right dashed ticket stub: Dual path (Cindy + Personal API Keys) */}
            <div className='flex flex-col justify-between gap-5 border-t border-dashed border-[var(--campus-border-dashed)] bg-[var(--campus-stub-bg)] p-6 lg:border-t-0 lg:border-l'>
              <div className='space-y-3'>
                <h3 className='text-base font-bold tracking-tight'>
                  {t('Use your school AI in Cindy')}
                </h3>
                <ol className='space-y-2.5 text-sm leading-relaxed'>
                  {cindySteps.map((step, index) => (
                    <li
                      key={step}
                      className='grid grid-cols-[22px_1fr] items-start gap-2.5'
                    >
                      <span className='bg-primary text-primary-foreground mt-0.5 grid size-[22px] place-items-center rounded-full text-xs font-bold'>
                        {index + 1}
                      </span>
                      <span className='text-muted-foreground'>{step}</span>
                    </li>
                  ))}
                </ol>
              </div>

              <div className='space-y-3'>
                {plugin && (
                  <div className='flex flex-wrap items-center gap-2'>
                    <Button
                      size='sm'
                      className='w-full sm:w-auto'
                      render={
                        <a
                          href='/api/cindy/plugin'
                          download={plugin.filename}
                        />
                      }
                    >
                      <Download className='size-4' data-icon='inline-start' />
                      {t('Download Cindy plugin')}
                    </Button>
                    {plugin.version && (
                      <span className='text-muted-foreground text-xs'>
                        {t('Version {{version}}', { version: plugin.version })}
                      </span>
                    )}
                  </div>
                )}

                <div className='border-border flex items-center justify-between gap-2 border-t pt-3'>
                  <span className='text-muted-foreground text-xs'>
                    {t('Need Cursor, Python, or custom apps?')}
                  </span>
                  <Button
                    variant='outline'
                    size='sm'
                    render={<Link to='/keys' />}
                  >
                    <KeyRound className='size-3.5' data-icon='inline-start' />
                    {t('API Keys')}
                  </Button>
                </div>
              </div>
            </div>
          </section>

          {/* Unified 3-Column Secondary Band */}
          <section className='bg-card divide-border grid overflow-hidden rounded-xl border md:grid-cols-3 md:divide-x'>
            {/* Available Models */}
            <div className='flex flex-col justify-between gap-4 p-5'>
              <div className='space-y-3'>
                <div className='flex items-center gap-2'>
                  <Layers className='text-primary size-4' />
                  <h3 className='text-sm font-semibold'>
                    {t('Available models')}
                  </h3>
                </div>
                {renderModelsList()}
              </div>
              {modelsQuery.data && modelsQuery.data.length > 8 && (
                <p className='text-muted-foreground text-xs'>
                  {t('Showing 8 of {{count}} available models', {
                    count: modelsQuery.data.length,
                  })}
                </p>
              )}
            </div>

            {/* Authorized Devices & Personal Keys */}
            <div className='border-border flex flex-col justify-between gap-4 border-t p-5 md:border-t-0'>
              <div className='space-y-3'>
                <div className='flex items-center gap-2'>
                  <Laptop className='text-primary size-4' />
                  <h3 className='text-sm font-semibold'>
                    {t('Authorized devices')}
                  </h3>
                </div>
                {devices.length > 0 ? (
                  <ul className='divide-y text-sm'>
                    {devices.slice(0, 6).map((device) => (
                      <li
                        key={device.id}
                        className='flex items-center justify-between gap-2 py-2'
                      >
                        <span className='truncate font-medium'>
                          {device.name.slice(CINDY_DEVICE_PREFIX.length)}
                        </span>
                        <span className='text-muted-foreground shrink-0 text-xs tabular-nums'>
                          {device.expired_time === -1
                            ? t('Never expires')
                            : t('Expires in {{days}} days', {
                                days: Math.max(
                                  1,
                                  Math.ceil(
                                    (device.expired_time - Date.now() / 1000) /
                                      DAY_SECONDS
                                  )
                                ),
                              })}
                        </span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <div className='space-y-1 text-sm leading-relaxed'>
                    <p className='font-medium'>
                      {t('No authorized devices yet')}
                    </p>
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        'After you authorize Cindy, this computer appears here and can be revoked at any time.'
                      )}
                    </p>
                  </div>
                )}
              </div>
              <Link
                to='/keys'
                className='text-primary inline-flex items-center gap-1 text-xs font-medium hover:underline'
              >
                {t('Manage in API Keys')}
                <ArrowRight className='size-3.5' />
              </Link>
            </div>

            {/* 7-Day Usage */}
            <div className='border-border flex flex-col justify-between gap-4 border-t p-5 md:border-t-0'>
              <div className='space-y-3'>
                <div className='flex items-center justify-between gap-2'>
                  <h3 className='text-sm font-semibold'>{t('Last 7 days')}</h3>
                  <span className='text-xs font-semibold tabular-nums'>
                    {formatQuotaWithCurrency(weekTotal)}
                  </span>
                </div>
                <div
                  className='border-border grid h-[108px] grid-cols-7 items-end gap-2 border-b pb-1'
                  role='img'
                  aria-label={t('Usage in the last 7 days: {{value}}', {
                    value: formatQuotaWithCurrency(weekTotal),
                  })}
                >
                  {daily.map((day) => {
                    const height =
                      peak > 0 && day.quota > 0
                        ? Math.max((day.quota / peak) * 100, 8)
                        : 0
                    return (
                      <div
                        key={day.key}
                        className='flex h-full flex-col items-center justify-end gap-1'
                        title={`${day.month}/${day.day}: ${formatQuotaWithCurrency(day.quota)}`}
                      >
                        <div className='flex w-full flex-1 items-end'>
                          <div
                            className='bg-primary/85 w-full rounded-t-sm transition-all'
                            style={{ height: `${height}%` }}
                          />
                        </div>
                      </div>
                    )
                  })}
                </div>
                <div className='text-muted-foreground grid grid-cols-7 text-center text-[11px] tabular-nums'>
                  {daily.map((day) => (
                    <span key={day.key}>
                      {day.month}/{day.day}
                    </span>
                  ))}
                </div>
              </div>
              <Link
                to='/usage-logs'
                className='text-primary inline-flex items-center gap-1 text-xs font-medium hover:underline'
              >
                {t('View Usage Logs')}
                <ArrowRight className='size-3.5' />
              </Link>
            </div>
          </section>

          {/* Recent Point Pool Claims (if any) */}
          {myClaims.length > 0 && (
            <section className='bg-card rounded-xl border p-5'>
              <div className='mb-3 flex items-center justify-between gap-2'>
                <h3 className='text-sm font-semibold'>
                  {t('My Claimed Point Pools')}
                </h3>
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {t('{{count}} records', { count: myClaims.length })}
                </span>
              </div>
              <div className='divide-y text-sm'>
                {myClaims.slice(0, 6).map((item) => (
                  <div
                    key={item.id}
                    className='flex items-center justify-between gap-3 py-2'
                  >
                    <div className='min-w-0'>
                      <span className='font-medium'>{item.pool_name}</span>
                      <span className='text-muted-foreground ml-2 font-mono text-xs'>
                        {item.claim_code}
                      </span>
                    </div>
                    <div className='flex shrink-0 items-center gap-3 tabular-nums'>
                      <span className='text-success font-semibold'>
                        +{formatQuotaWithCurrency(item.quota)}
                      </span>
                      <span className='text-muted-foreground text-xs'>
                        {new Date(item.claimed_time * 1000).toLocaleDateString(
                          locale
                        )}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
