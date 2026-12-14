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
import { Check, Link2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  SideDrawerSection,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { parseQuotaFromDollars } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { createPointPool, refreshAuthUser } from '../api'
import type { PointPool } from '../types'

interface CreatePoolSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (pool: PointPool) => void
}

type ExpiryMode = 'quick' | 'date'

const QUICK_HOURS = [
  { labelKey: '24 Hours', hours: 24 },
  { labelKey: '3 Days', hours: 72 },
  { labelKey: '7 Days', hours: 168 },
  { labelKey: '30 Days', hours: 720 },
  { labelKey: 'Never expires', hours: 0 },
] as const

function formatLocalDateTimeInput(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function defaultExpiryLocalInput(): string {
  return formatLocalDateTimeInput(new Date(Date.now() + 7 * 24 * 3600 * 1000))
}

function defaultScheduleStartInput(): string {
  return formatLocalDateTimeInput(new Date())
}

function defaultScheduleEndInput(): string {
  return formatLocalDateTimeInput(new Date(Date.now() + 2 * 3600 * 1000))
}

export function CreatePoolSheet({
  open,
  onOpenChange,
  onCreated,
}: CreatePoolSheetProps) {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const isAdmin = Boolean(user && user.role >= ROLE.ADMIN)
  const personalBalance = Number(user?.quota ?? 0)

  const [name, setName] = useState('')
  const [totalUsd, setTotalUsd] = useState('10')
  const [perUserUsd, setPerUserUsd] = useState('1')
  const [selectedModels, setSelectedModels] = useState<string[]>([])
  const [customModels, setCustomModels] = useState('')
  const [expiryMode, setExpiryMode] = useState<ExpiryMode>('quick')
  const [expireHours, setExpireHours] = useState('24')
  const [expireDate, setExpireDate] = useState(defaultExpiryLocalInput)
  const [scheduleEnabled, setScheduleEnabled] = useState(false)
  const [scheduleStartAt, setScheduleStartAt] = useState(
    defaultScheduleStartInput
  )
  const [scheduleEndAt, setScheduleEndAt] = useState(defaultScheduleEndInput)
  const [autoCloseOnExpiry, setAutoCloseOnExpiry] = useState(true)
  const [reclaimClaimedOnClose, setReclaimClaimedOnClose] = useState(true)
  const [submitting, setSubmitting] = useState(false)

  const modelsQuery = useQuery({
    queryKey: ['point-pool-available-models'],
    queryFn: async () => {
      const res = await api.get<{
        success: boolean
        message?: string
        data?: string[]
      }>('/api/user/models')
      return requireServerSuccess(res.data).data ?? []
    },
    enabled: open,
    staleTime: 60 * 1000,
  })

  const availableModels = modelsQuery.data ?? []

  const parsedTotal = parseQuotaFromDollars(Number(totalUsd) || 0)
  const parsedPerUser = parseQuotaFromDollars(Number(perUserUsd) || 0)
  const estimatedSeats =
    parsedTotal > 0 && parsedPerUser > 0
      ? Math.floor(parsedTotal / parsedPerUser)
      : 0
  const exceedsTeacherBalance = !isAdmin && parsedTotal > personalBalance

  const toggleModel = (model: string) => {
    setSelectedModels((prev) =>
      prev.includes(model) ? prev.filter((m) => m !== model) : [...prev, model]
    )
  }

  const resetForm = () => {
    setName('')
    setTotalUsd('10')
    setPerUserUsd('1')
    setSelectedModels([])
    setCustomModels('')
    setExpiryMode('quick')
    setExpireHours('24')
    setExpireDate(defaultExpiryLocalInput())
    setScheduleEnabled(false)
    setScheduleStartAt(defaultScheduleStartInput())
    setScheduleEndAt(defaultScheduleEndInput())
    setAutoCloseOnExpiry(true)
    setReclaimClaimedOnClose(true)
  }

  const resolveExpiresAt = (): number | null => {
    if (expiryMode === 'quick') {
      const hours = Number(expireHours)
      if (Number.isFinite(hours) && hours > 0) {
        return Math.floor(Date.now() / 1000 + hours * 3600)
      }
      return 0
    }
    if (!expireDate) return 0
    const ts = Math.floor(new Date(expireDate).getTime() / 1000)
    if (!Number.isFinite(ts) || ts <= Math.floor(Date.now() / 1000)) {
      return null
    }
    return ts
  }

  const hasExpiry =
    expiryMode === 'quick'
      ? Number.isFinite(Number(expireHours)) && Number(expireHours) > 0
      : Boolean(expireDate)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) {
      toast.error(t('Please enter a point pool name'))
      return
    }
    if (parsedTotal <= 0 || parsedPerUser <= 0 || parsedPerUser > parsedTotal) {
      toast.error(
        t('Total budget must be greater than or equal to per-user quota')
      )
      return
    }
    if (exceedsTeacherBalance) {
      toast.error(t('Insufficient personal balance to fund this point pool'))
      return
    }
    const expiresAt = resolveExpiresAt()
    if (expiresAt === null) {
      toast.error(t('Expiry date must be in the future'))
      return
    }
    let scheduleStartTs = 0
    let scheduleEndTs = 0
    if (scheduleEnabled) {
      if (!scheduleStartAt || !scheduleEndAt) {
        toast.error(
          t('Please select both start and end date/time for the claim window')
        )
        return
      }
      scheduleStartTs = Math.floor(new Date(scheduleStartAt).getTime() / 1000)
      scheduleEndTs = Math.floor(new Date(scheduleEndAt).getTime() / 1000)
      if (
        !Number.isFinite(scheduleStartTs) ||
        !Number.isFinite(scheduleEndTs) ||
        scheduleStartTs <= 0 ||
        scheduleEndTs <= 0
      ) {
        toast.error(
          t('Please select both start and end date/time for the claim window')
        )
        return
      }
      if (scheduleEndTs <= scheduleStartTs) {
        toast.error(t('Claim window end time must be after start time'))
        return
      }
      if (expiresAt > 0 && scheduleStartTs >= expiresAt) {
        toast.error(t('Claim window start time must be before pool expiry'))
        return
      }
    }

    const modelsValue =
      availableModels.length > 0
        ? selectedModels.join(', ')
        : customModels.trim()

    setSubmitting(true)
    try {
      const created = await createPointPool({
        name: name.trim(),
        total_budget: parsedTotal,
        per_user_quota: parsedPerUser,
        models: modelsValue,
        schedule_enabled: scheduleEnabled,
        schedule_start_at: scheduleEnabled ? scheduleStartTs : 0,
        schedule_end_at: scheduleEnabled ? scheduleEndTs : 0,
        expires_at: expiresAt,
        auto_close_on_expiry: autoCloseOnExpiry && expiresAt > 0,
        reclaim_claimed_on_close: reclaimClaimedOnClose,
      })
      await refreshAuthUser()
      toast.success(t('Point pool created successfully'))
      resetForm()
      onCreated(created)
      onOpenChange(false)
    } catch (error) {
      handleServerError(error, t('Failed to create point pool'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{t('Create Point Pool')}</SheetTitle>
          <SheetDescription>
            {isAdmin
              ? t(
                  'Configure budget, validity, claim window, and shareable link. Admin pools do not deduct from your personal balance.'
                )
              : t(
                  'Allocate quota from your personal balance into a shareable class pool. Unused budget is automatically refunded when closed.'
                )}
          </SheetDescription>
        </SheetHeader>

        <form
          id='create-point-pool-form'
          onSubmit={handleSubmit}
          className={sideDrawerFormClassName()}
        >
          {!isAdmin && (
            <div className='rounded-lg border bg-[var(--campus-stub-bg)] px-4 py-3 text-sm'>
              <div className='flex items-center justify-between gap-2'>
                <span className='text-muted-foreground'>
                  {t('Your available balance')}
                </span>
                <span className='font-semibold tabular-nums'>
                  {formatQuotaWithCurrency(personalBalance)}
                </span>
              </div>
              {exceedsTeacherBalance && (
                <p className='text-destructive mt-1 text-xs'>
                  {t('Requested budget exceeds your available balance.')}
                </p>
              )}
            </div>
          )}

          {/* Section 1: Name & Models */}
          <SideDrawerSection>
            <div className='space-y-2'>
              <Label htmlFor='pool-name'>{t('Pool Name')}</Label>
              <Input
                id='pool-name'
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('e.g. Week 3 Prompt Engineering Workshop')}
                maxLength={100}
                required
              />
            </div>

            <div className='space-y-2'>
              <div className='flex items-center justify-between gap-2'>
                <Label>{t('Recommended Models (Optional)')}</Label>
                {selectedModels.length > 0 && (
                  <button
                    type='button'
                    onClick={() => setSelectedModels([])}
                    className='text-muted-foreground hover:text-foreground text-xs underline-offset-2 hover:underline'
                  >
                    {t('Clear selection')}
                  </button>
                )}
              </div>

              {availableModels.length > 0 ? (
                <div className='flex max-h-32 flex-wrap gap-1.5 overflow-y-auto rounded-lg border p-2.5'>
                  {availableModels.map((model) => {
                    const active = selectedModels.includes(model)
                    return (
                      <button
                        key={model}
                        type='button'
                        onClick={() => toggleModel(model)}
                        className={cn(
                          'inline-flex items-center gap-1 rounded-md border px-2.5 py-1 text-xs font-medium transition-colors',
                          active
                            ? 'border-primary bg-primary text-primary-foreground'
                            : 'border-border bg-card text-foreground hover:bg-muted'
                        )}
                      >
                        {active && <Check className='size-3' />}
                        <span>{model}</span>
                      </button>
                    )
                  })}
                </div>
              ) : (
                <Input
                  id='pool-models'
                  value={customModels}
                  onChange={(e) => setCustomModels(e.target.value)}
                  placeholder='gpt-4o-mini, claude-sonnet'
                />
              )}
              <p className='text-muted-foreground text-xs'>
                {selectedModels.length === 0
                  ? t('Leave unselected to display all school-enabled models.')
                  : t('Selected {{count}} models to display on the class pass.', {
                      count: selectedModels.length,
                    })}
              </p>
            </div>
          </SideDrawerSection>

          {/* Section 2: Budget & Share Mode */}
          <SideDrawerSection>
            <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
              <div className='space-y-2'>
                <Label htmlFor='pool-total-usd'>
                  {t('Total Budget (USD)')}
                </Label>
                <Input
                  id='pool-total-usd'
                  type='number'
                  min='0.01'
                  step='0.01'
                  value={totalUsd}
                  onChange={(e) => setTotalUsd(e.target.value)}
                  className='tabular-nums'
                  required
                />
              </div>

              <div className='space-y-2'>
                <Label htmlFor='pool-per-user-usd'>
                  {t('Quota Per Student (USD)')}
                </Label>
                <Input
                  id='pool-per-user-usd'
                  type='number'
                  min='0.01'
                  step='0.01'
                  value={perUserUsd}
                  onChange={(e) => setPerUserUsd(e.target.value)}
                  className='tabular-nums'
                  required
                />
              </div>
            </div>

            <div className='border-border bg-muted/40 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3.5 py-2.5 text-xs'>
              <span className='text-muted-foreground tabular-nums'>
                {t('Estimated claimable seats: {{count}} students', {
                  count: estimatedSeats,
                })}
              </span>
              <span className='text-foreground inline-flex items-center gap-1.5 font-medium'>
                <Link2 className='text-primary size-3.5' />
                {t('Share via Claim Link & Code')}
              </span>
            </div>
          </SideDrawerSection>

          {/* Section 3: Validity (Quick vs Specific Date) */}
          <SideDrawerSection>
            <div className='space-y-2.5'>
              <Label>{t('Validity Period')}</Label>
              <div className='bg-muted grid grid-cols-2 gap-1 rounded-lg p-1'>
                <button
                  type='button'
                  onClick={() => setExpiryMode('quick')}
                  className={cn(
                    'rounded-md py-1.5 text-xs font-medium transition-colors',
                    expiryMode === 'quick'
                      ? 'bg-card text-foreground border shadow-2xs'
                      : 'text-muted-foreground hover:text-foreground'
                  )}
                >
                  {t('Quick Duration')}
                </button>
                <button
                  type='button'
                  onClick={() => setExpiryMode('date')}
                  className={cn(
                    'rounded-md py-1.5 text-xs font-medium transition-colors',
                    expiryMode === 'date'
                      ? 'bg-card text-foreground border shadow-2xs'
                      : 'text-muted-foreground hover:text-foreground'
                  )}
                >
                  {t('Specific Date')}
                </button>
              </div>

              {expiryMode === 'quick' ? (
                <div className='space-y-2'>
                  <div className='flex flex-wrap gap-1.5'>
                    {QUICK_HOURS.map((opt) => {
                      const active = String(opt.hours) === expireHours
                      return (
                        <button
                          key={opt.hours}
                          type='button'
                          onClick={() => setExpireHours(String(opt.hours))}
                          className={cn(
                            'rounded-md border px-2.5 py-1 text-xs font-medium transition-colors',
                            active
                              ? 'border-primary bg-primary text-primary-foreground'
                              : 'border-border bg-card text-muted-foreground hover:text-foreground'
                          )}
                        >
                          {t(opt.labelKey)}
                        </button>
                      )
                    })}
                  </div>
                  <div className='flex items-center gap-2'>
                    <Input
                      id='pool-expire-hours'
                      type='number'
                      min='0'
                      step='1'
                      value={expireHours}
                      onChange={(e) => setExpireHours(e.target.value)}
                      className='w-28 tabular-nums'
                    />
                    <span className='text-muted-foreground text-xs'>
                      {t('hours (0 = never expires)')}
                    </span>
                  </div>
                </div>
              ) : (
                <Input
                  id='pool-expire-date'
                  type='datetime-local'
                  value={expireDate}
                  onChange={(e) => setExpireDate(e.target.value)}
                  className='tabular-nums'
                />
              )}

              <div className='mt-1 flex items-center justify-between gap-3 border-t pt-3'>
                <div className='space-y-0.5'>
                  <Label htmlFor='pool-auto-close-switch'>
                    {t('Auto-refund unclaimed budget when it ends')}
                  </Label>
                  <p className='text-muted-foreground text-xs'>
                    {hasExpiry
                      ? t(
                          'When the end time passes, the pool closes automatically and any unclaimed budget returns to your balance.'
                        )
                      : t('Set an end time above to enable automatic refund.')}
                  </p>
                </div>
                <Switch
                  id='pool-auto-close-switch'
                  checked={autoCloseOnExpiry && hasExpiry}
                  disabled={!hasExpiry}
                  onCheckedChange={setAutoCloseOnExpiry}
                />
              </div>

              <div className='mt-1 flex items-center justify-between gap-3 border-t pt-3'>
                <div className='space-y-0.5'>
                  <Label htmlFor='pool-reclaim-switch'>
                    {t('Take back unused points students already claimed')}
                  </Label>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'When the pool closes, pull back whatever students claimed but have not spent. The budget no one claimed always returns either way.'
                    )}
                  </p>
                </div>
                <Switch
                  id='pool-reclaim-switch'
                  checked={reclaimClaimedOnClose}
                  onCheckedChange={setReclaimClaimedOnClose}
                />
              </div>
            </div>
          </SideDrawerSection>

          {/* Section 4: Open Claim Window */}
          <SideDrawerSection>
            <div className='flex items-center justify-between gap-3'>
              <div className='space-y-0.5'>
                <Label htmlFor='pool-schedule-switch'>
                  {t('Restrict Claim Window')}
                </Label>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Only allow students to claim within the selected date and time range.'
                  )}
                </p>
              </div>
              <Switch
                id='pool-schedule-switch'
                checked={scheduleEnabled}
                onCheckedChange={setScheduleEnabled}
              />
            </div>

            {scheduleEnabled && (
              <div className='grid grid-cols-1 gap-3 pt-2 sm:grid-cols-2'>
                <div className='space-y-1.5'>
                  <Label htmlFor='pool-schedule-start-at'>
                    {t('Claim Start Time')}
                  </Label>
                  <Input
                    id='pool-schedule-start-at'
                    type='datetime-local'
                    value={scheduleStartAt}
                    onChange={(e) => setScheduleStartAt(e.target.value)}
                    className='tabular-nums'
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor='pool-schedule-end-at'>
                    {t('Claim End Time')}
                  </Label>
                  <Input
                    id='pool-schedule-end-at'
                    type='datetime-local'
                    value={scheduleEndAt}
                    onChange={(e) => setScheduleEndAt(e.target.value)}
                    className='tabular-nums'
                  />
                </div>
              </div>
            )}
          </SideDrawerSection>
        </form>

        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' type='button' />}>
            {t('Cancel')}
          </SheetClose>
          <Button
            type='submit'
            form='create-point-pool-form'
            disabled={submitting || exceedsTeacherBalance}
          >
            {submitting ? t('Creating...') : t('Create Point Pool')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
