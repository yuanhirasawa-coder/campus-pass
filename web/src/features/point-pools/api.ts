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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'

import type {
  CourseGroup,
  CreatePointPoolPayload,
  PointPool,
  PointPoolAnalytics,
  PointPoolAnalyticsParams,
  JoinCourseResult,
  JoinedCourse,
  PointPoolClaim,
  PointPoolClaimPreview,
  PointPoolStatus,
  SchoolLedgerSummary,
  UserPointPoolClaimView,
} from './types'

interface ApiResult<T> {
  success: boolean
  message?: string
  data?: T
}

export async function listPointPools(mineOnly = false): Promise<PointPool[]> {
  const res = await api.get<ApiResult<PointPool[]>>('/api/pool/', {
    params: mineOnly ? { mine: '1' } : undefined,
  })
  return requireServerSuccess(res.data).data ?? []
}

export async function createPointPool(
  payload: CreatePointPoolPayload
): Promise<PointPool> {
  const res = await api.post<ApiResult<PointPool>>('/api/pool/', payload)
  const created = requireServerSuccess(res.data).data
  if (!created) {
    throw new Error('Failed to create point pool')
  }
  return created
}

export async function updatePointPoolStatus(
  poolId: number,
  status: PointPoolStatus
): Promise<{ pool: PointPool; refunded: number }> {
  const res = await api.patch<
    ApiResult<{ pool: PointPool; refunded: number }>
  >(`/api/pool/${poolId}/status`, { status })
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to update point pool status')
  }
  return data
}

export async function listPointPoolClaims(
  poolId: number
): Promise<PointPoolClaim[]> {
  const res = await api.get<ApiResult<PointPoolClaim[]>>(
    `/api/pool/${poolId}/claims`
  )
  return requireServerSuccess(res.data).data ?? []
}

export async function previewPointPoolClaim(
  code: string
): Promise<PointPoolClaimPreview> {
  const res = await api.get<ApiResult<PointPoolClaimPreview>>(
    `/api/pool/claim/${encodeURIComponent(code.trim())}`
  )
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Point pool not found')
  }
  return data
}

export async function claimPointPool(
  code: string
): Promise<{ pool_id: number; pool_name: string; quota: number }> {
  const res = await api.post<
    ApiResult<{ pool_id: number; pool_name: string; quota: number }>
  >('/api/pool/claim', { code: code.trim() })
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to claim point pool')
  }
  return data
}

export async function listMyPointPoolClaims(): Promise<
  UserPointPoolClaimView[]
> {
  const res = await api.get<ApiResult<UserPointPoolClaimView[]>>(
    '/api/pool/my-claims'
  )
  return requireServerSuccess(res.data).data ?? []
}

export async function getSchoolLedger(): Promise<SchoolLedgerSummary> {
  const res = await api.get<ApiResult<SchoolLedgerSummary>>('/api/pool/ledger')
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to load school ledger')
  }
  return data
}

export async function getPointPoolAnalytics(
  params: PointPoolAnalyticsParams = {}
): Promise<PointPoolAnalytics> {
  const res = await api.get<ApiResult<PointPoolAnalytics>>(
    '/api/pool/analytics',
    {
      params: {
        pool_id: params.pool_id || undefined,
        user_id: params.user_id || undefined,
        start_timestamp: params.start_timestamp || undefined,
        end_timestamp: params.end_timestamp || undefined,
      },
    }
  )
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to load point pool analytics')
  }
  return data
}

export async function refreshAuthUser(): Promise<AuthUser | null> {
  try {
    const res = await api.get<ApiResult<AuthUser>>('/api/user/self')
    if (res.data?.success && res.data.data) {
      useAuthStore.getState().auth.setUser(res.data.data)
      return res.data.data
    }
  } catch {
    // Non-fatal; caller can still show updated query data.
  }
  return null
}

export async function listCourseGroups(): Promise<CourseGroup[]> {
  const res = await api.get<ApiResult<CourseGroup[]>>('/api/course/')
  return requireServerSuccess(res.data).data ?? []
}

export async function createCourseGroup(name: string): Promise<CourseGroup> {
  const res = await api.post<ApiResult<CourseGroup>>('/api/course/', {
    name: name.trim(),
  })
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to create course')
  }
  return data
}

export async function joinCourse(code: string): Promise<JoinCourseResult> {
  const res = await api.post<ApiResult<JoinCourseResult>>('/api/course/join', {
    code: code.trim(),
  })
  const data = requireServerSuccess(res.data).data
  if (!data) {
    throw new Error('Failed to join course')
  }
  return data
}

export async function listMyCourses(): Promise<JoinedCourse[]> {
  const res = await api.get<ApiResult<JoinedCourse[]>>('/api/course/my')
  return requireServerSuccess(res.data).data ?? []
}

export function buildClaimUrl(claimCode: string): string {
  if (typeof window === 'undefined') {
    return `/claim/${claimCode}`
  }
  return `${window.location.origin}/claim/${claimCode}`
}

export function formatClaimWindowRange(
  startAt: number,
  endAt: number,
  locale?: string
): string {
  const start = new Date(startAt * 1000)
  const end = new Date(endAt * 1000)
  const sameDay =
    start.getFullYear() === end.getFullYear() &&
    start.getMonth() === end.getMonth() &&
    start.getDate() === end.getDate()

  const dateTimeFmt = new Intl.DateTimeFormat(locale, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
  if (sameDay) {
    const timeFmt = new Intl.DateTimeFormat(locale, {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    })
    return `${dateTimeFmt.format(start)} – ${timeFmt.format(end)}`
  }
  return `${dateTimeFmt.format(start)} – ${dateTimeFmt.format(end)}`
}
