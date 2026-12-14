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

export const POINT_POOL_STATUS = {
  ACTIVE: 1,
  PAUSED: 2,
  CLOSED: 3,
} as const

export type PointPoolStatus =
  (typeof POINT_POOL_STATUS)[keyof typeof POINT_POOL_STATUS]

export interface PointPool {
  id: number
  creator_id: number
  creator_role: number
  creator_name: string
  name: string
  claim_code: string
  status: PointPoolStatus
  total_budget: number
  used_budget: number
  per_user_quota: number
  models: string
  schedule_enabled: number
  schedule_days: string
  schedule_start: string
  schedule_end: string
  schedule_start_at: number
  schedule_end_at: number
  expires_at: number
  auto_close_on_expiry: number
  reclaim_claimed_on_close: number
  course_group_id: number
  created_time: number
  updated_time: number
  claim_count: number
}

export interface PointPoolClaim {
  id: number
  pool_id: number
  user_id: number
  username: string
  quota: number
  claimed_time: number
}

export interface UserPointPoolClaimView {
  id: number
  pool_id: number
  pool_name: string
  claim_code: string
  quota: number
  claimed_time: number
}

export interface PointPoolClaimPreview {
  id: number
  name: string
  claim_code: string
  creator_name: string
  status: PointPoolStatus
  per_user_quota: number
  remaining_budget: number
  models: string
  schedule_enabled: boolean
  schedule_days: string
  schedule_start: string
  schedule_end: string
  schedule_start_at: number
  schedule_end_at: number
  expires_at: number
  already_claimed: boolean
  in_window: boolean
  expired: boolean
  claimable: boolean
}

export interface SchoolLedgerSummary {
  total_user_quota: number
  total_user_used: number
  total_pool_budget: number
  total_pool_claimed: number
  total_pool_unclaimed: number
  total_reclaimed: number
  active_pool_count: number
  paused_pool_count: number
  total_user_count: number
  teacher_count: number
  student_count: number
}

export interface AnalyticsUserOption {
  user_id: number
  username: string
}

export interface PointPoolAnalytics {
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  success_requests: number
  error_requests: number
  total_requests: number
  consumed_quota: number
  active_users: number
  period_pools: PointPool[]
  pool_options: PointPool[]
  user_options: AnalyticsUserOption[]
}

export interface PointPoolAnalyticsParams {
  pool_id?: number
  user_id?: number
  start_timestamp?: number
  end_timestamp?: number
}

export interface CreatePointPoolPayload {
  name: string
  total_budget: number
  per_user_quota: number
  models?: string
  schedule_enabled?: boolean
  schedule_days?: string
  schedule_start?: string
  schedule_end?: string
  schedule_start_at?: number
  schedule_end_at?: number
  expires_at?: number
  auto_close_on_expiry?: boolean
  reclaim_claimed_on_close?: boolean
  course_group_id?: number
}

export interface CourseGroup {
  id: number
  teacher_id: number
  teacher_name: string
  name: string
  join_code: string
  status: number
  created_time: number
  updated_time: number
  member_count: number
}

export interface CoursePoolView {
  id: number
  name: string
  claim_code: string
  per_user_quota: number
  remaining_budget: number
  expires_at: number
  in_window: boolean
  already_claimed: boolean
  claimable: boolean
}

export interface JoinedCourse {
  id: number
  name: string
  teacher_name: string
  joined_time: number
  pools: CoursePoolView[]
}

export interface JoinCourseResult {
  id: number
  name: string
  teacher_name: string
  already: boolean
}
