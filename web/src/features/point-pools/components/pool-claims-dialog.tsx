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
import { useTranslation } from 'react-i18next'

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'

import { listPointPoolClaims } from '../api'
import type { PointPool } from '../types'

interface PoolClaimsDialogProps {
  pool: PointPool | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function PoolClaimsDialog({
  pool,
  open,
  onOpenChange,
}: PoolClaimsDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const poolId = pool?.id
  const claimsQuery = useQuery({
    queryKey: ['point-pool-claims', poolId],
    queryFn: () => (poolId ? listPointPoolClaims(poolId) : Promise.resolve([])),
    enabled: open && Boolean(poolId),
  })

  const renderClaimsBody = () => {
    if (claimsQuery.isPending) {
      return (
        <p className='text-muted-foreground py-8 text-center text-sm'>
          {t('Loading...')}
        </p>
      )
    }
    if (claimsQuery.data && claimsQuery.data.length > 0) {
      return (
        <div className='divide-y rounded-lg border'>
          {claimsQuery.data.map((claim) => (
            <div
              key={claim.id}
              className='flex items-center justify-between gap-3 px-4 py-2.5 text-sm'
            >
              <div className='min-w-0'>
                <div className='truncate font-medium'>
                  {claim.username || `#${claim.user_id}`}
                </div>
                <div className='text-muted-foreground text-xs tabular-nums'>
                  {new Date(claim.claimed_time * 1000).toLocaleString(locale)}
                </div>
              </div>
              <span className='text-success shrink-0 font-semibold tabular-nums'>
                +{formatQuotaWithCurrency(claim.quota)}
              </span>
            </div>
          ))}
        </div>
      )
    }
    return (
      <p className='text-muted-foreground py-8 text-center text-sm'>
        {t('No claims yet. Share the claim link with your class.')}
      </p>
    )
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>{pool?.name ?? t('Claim Records')}</DialogTitle>
          <DialogDescription>
            {t('Students and users who have claimed quota from this pool.')}
          </DialogDescription>
        </DialogHeader>

        <div className='max-h-[380px] overflow-y-auto'>{renderClaimsBody()}</div>
      </DialogContent>
    </Dialog>
  )
}
