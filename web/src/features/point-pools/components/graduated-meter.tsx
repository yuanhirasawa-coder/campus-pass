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
import { cn } from '@/lib/utils'

interface GraduatedMeterProps {
  /** Ratio filled from 0 to 100. */
  percent: number
  /** Semantic tone for fill color. */
  tone?: 'primary' | 'success' | 'warning' | 'danger' | 'neutral'
  className?: string
  'aria-label'?: string
}

const TONE_CLASS: Record<NonNullable<GraduatedMeterProps['tone']>, string> = {
  primary: 'bg-primary',
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  neutral: 'bg-muted-foreground/50',
}

/**
 * Campus Pass 4-segment graduated horizontal quota meter with 25% tick marks.
 */
export function GraduatedMeter({
  percent,
  tone = 'primary',
  className,
  'aria-label': ariaLabel,
}: GraduatedMeterProps) {
  const clamped = Math.max(0, Math.min(100, Number.isFinite(percent) ? percent : 0))

  return (
    <div
      role='progressbar'
      aria-valuenow={Math.round(clamped)}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label={ariaLabel}
      className={cn(
        'relative h-2.5 w-full overflow-hidden rounded-full bg-[var(--campus-meter-track)]',
        className
      )}
    >
      <div
        className={cn(
          'h-full rounded-full transition-[width] duration-300 ease-out',
          TONE_CLASS[tone]
        )}
        style={{ width: `${clamped}%` }}
      />
      <span
        aria-hidden='true'
        className='bg-card/85 pointer-events-none absolute inset-y-0 left-1/4 w-px'
      />
      <span
        aria-hidden='true'
        className='bg-card/85 pointer-events-none absolute inset-y-0 left-2/4 w-px'
      />
      <span
        aria-hidden='true'
        className='bg-card/85 pointer-events-none absolute inset-y-0 left-3/4 w-px'
      />
    </div>
  )
}
