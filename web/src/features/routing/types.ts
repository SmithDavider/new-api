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

export type RouteHealthState = 'closed' | 'open' | 'half_open'

export interface RouteTargetOption {
  id: number
  name: string
  description: string
  healthy: boolean
  health_state: RouteHealthState
  circuit_open_until: number
  supported_models: string[]
  current: boolean
}

export interface RouteBindingOverview {
  id: number
  scope_type: RouteScopeType
  scope_id: string
  profile_id: number
  profile_name: string
  active_target_id: number
  active_target_name: string
  failover_enabled: boolean
  allow_owner_switch: boolean
  can_switch: boolean
  version: number
  targets: RouteTargetOption[]
}

export type RouteScopeType = 'token' | 'user' | 'group' | 'global'

export interface RouteTokenOverview {
  token_id: number
  token_name: string
  token_group: string
  status: number
  binding?: RouteBindingOverview
  inherited: boolean
  can_switch: boolean
  failover_default: boolean
}

export interface RouteOverview {
  enabled: boolean
  failover_default: boolean
  tokens: RouteTokenOverview[]
}

export interface RouteTarget {
  id: number
  profile_id: number
  name: string
  description: string
  sort_order: number
  enabled: boolean
  model_mapping: Record<string, string>
  channels: Array<{ id: number; target_id: number; channel_id: number }>
}

export interface RouteProfile {
  id: number
  name: string
  description: string
  enabled: boolean
  model_regex: string[]
  path_regex: string[]
  user_agent_contains: string[]
  circuit_failure_threshold: number
  circuit_success_threshold: number
  circuit_timeout_seconds: number
  created_time: number
  updated_time: number
  targets: RouteTarget[]
}

export interface RouteGlobalSetting {
  id: number
  enabled: boolean
  failover_default: boolean
  circuit_failure_threshold: number
  circuit_success_threshold: number
  circuit_timeout_seconds: number
}

export interface RouteBinding {
  id: number
  profile_id: number
  scope_type: RouteScopeType
  scope_id: string
  active_target_id: number
  previous_target_id: number
  failover_enabled: boolean
  enabled: boolean
  allow_owner_switch: boolean
  version: number
  created_time: number
  updated_time: number
}

export interface RouteAdminBinding extends RouteBinding {
  profile_name: string
  active_target_name: string
  affected_tokens: number
  scope_name: string
  scope_meta: string
}

export interface RouteScopeOption {
  value: string
  label: string
  description: string
}

export interface RouteHealthSnapshot {
  target_id: number
  model: string
  state: RouteHealthState
  failures: number
  successes: number
  open_until: number
  last_error: string
}

export interface RouteEvent {
  id: number
  request_id: string
  user_id: number
  token_id: number
  binding_id: number
  profile_id: number
  target_id: number
  target_name: string
  channel_id: number
  model: string
  path: string
  attempt: number
  outcome: 'success' | 'error' | 'failover' | string
  failover: boolean
  status_code: number
  error_class: string
  stream_started: boolean
  cache_affinity: boolean
  latency_ms: number
  created_time: number
}

export interface ApiResponse<T> {
  success: boolean
  message?: string
  data?: T
}
