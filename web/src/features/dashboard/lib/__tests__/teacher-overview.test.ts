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
import { describe, expect, it } from 'vitest'

import {
  activeCindyDevices,
  buildDailyUsage,
} from '@/features/dashboard/lib/teacher-overview'

const at = (y: number, m: number, d: number, h = 10) =>
  Math.floor(new Date(y, m - 1, d, h).getTime() / 1000)

describe('buildDailyUsage', () => {
  it('returns seven local days ending on the end date, summing each day', () => {
    const days = buildDailyUsage(
      [
        { created_at: at(2026, 11, 27, 9), quota: 200 },
        { created_at: at(2026, 11, 27, 16), quota: 800 },
        { created_at: at(2026, 11, 30, 8), quota: 200 },
      ],
      new Date(2026, 10, 30, 23, 59)
    )
    expect(days.map((d) => `${d.month}/${d.day}`)).toEqual([
      '11/24',
      '11/25',
      '11/26',
      '11/27',
      '11/28',
      '11/29',
      '11/30',
    ])
    expect(days.map((d) => d.quota)).toEqual([0, 0, 0, 1000, 0, 0, 200])
  })

  it('ignores records outside the window', () => {
    const days = buildDailyUsage(
      [{ created_at: at(2026, 11, 20), quota: 500 }],
      new Date(2026, 10, 30)
    )
    expect(days.every((d) => d.quota === 0)).toBe(true)
  })
})

describe('activeCindyDevices', () => {
  const now = at(2026, 12, 1)
  const key = (name: string, status: number, expired: number) => ({
    id: 1,
    name,
    status,
    expired_time: expired,
  })

  it('keeps only enabled, unexpired keys issued to Cindy devices', () => {
    const result = activeCindyDevices(
      [
        key('Cindy · Ms Lin MacBook', 1, now + 86400),
        key('Cindy · Old laptop', 1, now - 10),
        key('Cindy · Disabled', 2, -1),
        key('My script key', 1, -1),
        key('Cindy · Forever', 1, -1),
      ],
      now
    )
    expect(result.map((r) => r.name)).toEqual([
      'Cindy · Ms Lin MacBook',
      'Cindy · Forever',
    ])
  })
})
