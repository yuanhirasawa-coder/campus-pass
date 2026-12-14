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
/** API keys issued by the Cindy desktop authorization are named "Cindy · <device>". */
export const CINDY_DEVICE_PREFIX = 'Cindy · '

const TOKEN_STATUS_ENABLED = 1

export type DailyUsage = {
  key: string
  month: number
  day: number
  quota: number
}

type UsageRecord = { created_at: number; quota?: number }

type DeviceKey = {
  id: number
  name: string
  status: number
  expired_time: number
}

function localDayKey(date: Date): string {
  return `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`
}

/**
 * Sums usage records into one bucket per local calendar day, ending on the
 * day of `endDate` (inclusive). Days without usage stay at 0.
 */
export function buildDailyUsage(
  records: UsageRecord[],
  endDate: Date,
  days = 7
): DailyUsage[] {
  const buckets: DailyUsage[] = []
  const byKey = new Map<string, DailyUsage>()
  for (let offset = days - 1; offset >= 0; offset -= 1) {
    const date = new Date(
      endDate.getFullYear(),
      endDate.getMonth(),
      endDate.getDate() - offset
    )
    const bucket: DailyUsage = {
      key: localDayKey(date),
      month: date.getMonth() + 1,
      day: date.getDate(),
      quota: 0,
    }
    buckets.push(bucket)
    byKey.set(bucket.key, bucket)
  }
  for (const record of records) {
    const bucket = byKey.get(localDayKey(new Date(record.created_at * 1000)))
    if (bucket) bucket.quota += Number(record.quota) || 0
  }
  return buckets
}

/** Cindy devices that can still call models: enabled and not expired. */
export function activeCindyDevices<T extends DeviceKey>(
  keys: T[],
  nowSeconds: number
): T[] {
  return keys.filter(
    (key) =>
      key.name.startsWith(CINDY_DEVICE_PREFIX) &&
      key.status === TOKEN_STATUS_ENABLED &&
      (key.expired_time === -1 || key.expired_time > nowSeconds)
  )
}
