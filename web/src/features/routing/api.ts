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

import type {
  ApiResponse,
  RouteAdminBinding,
  RouteBinding,
  RouteEvent,
  RouteGlobalSetting,
  RouteHealthSnapshot,
  RouteOverview,
  RouteProfile,
  RouteScopeOption,
  RouteScopeType,
} from './types'

const adminPrefix = '/api/route/admin'

export async function getRouteOverview(): Promise<ApiResponse<RouteOverview>> {
  const res = await api.get('/api/route/overview')
  return res.data
}

export async function activateRouteBinding(
  bindingId: number,
  targetId: number,
  expectedVersion: number
): Promise<ApiResponse<RouteBinding>> {
  const res = await api.post(`/api/route/bindings/${bindingId}/activate`, {
    target_id: targetId,
    expected_version: expectedVersion,
  })
  return res.data
}

export async function updateRouteBindingFailover(
  bindingId: number,
  enabled: boolean,
  expectedVersion: number
): Promise<ApiResponse<RouteBinding>> {
  const res = await api.put(`/api/route/bindings/${bindingId}/failover`, {
    enabled,
    expected_version: expectedVersion,
  })
  return res.data
}

export async function getRouteEvents(
  includeAll = false,
  limit = 80
): Promise<ApiResponse<RouteEvent[]>> {
  const res = await api.get('/api/route/events', {
    params: { all: includeAll ? 1 : 0, limit },
  })
  return res.data
}

export async function getRouteSettings(): Promise<
  ApiResponse<RouteGlobalSetting>
> {
  const res = await api.get(`${adminPrefix}/settings`)
  return res.data
}

export async function getRouteScopeOptions(
  scopeType: RouteScopeType,
  keyword = ''
): Promise<ApiResponse<RouteScopeOption[]>> {
  const res = await api.get(`${adminPrefix}/scope-options`, {
    params: { scope_type: scopeType, keyword },
  })
  return res.data
}

export async function updateRouteSettings(
  setting: RouteGlobalSetting
): Promise<ApiResponse<RouteGlobalSetting>> {
  const res = await api.put(`${adminPrefix}/settings`, setting)
  return res.data
}

export async function getRouteProfiles(): Promise<ApiResponse<RouteProfile[]>> {
  const res = await api.get(`${adminPrefix}/profiles`)
  return res.data
}

export async function createRouteProfile(
  profile: RouteProfile
): Promise<ApiResponse<RouteProfile>> {
  const res = await api.post(`${adminPrefix}/profiles`, profile)
  return res.data
}

export async function updateRouteProfile(
  profile: RouteProfile
): Promise<ApiResponse<RouteProfile>> {
  const res = await api.put(`${adminPrefix}/profiles/${profile.id}`, profile)
  return res.data
}

export async function deleteRouteProfile(
  id: number
): Promise<ApiResponse<null>> {
  const res = await api.delete(`${adminPrefix}/profiles/${id}`)
  return res.data
}

export async function getRouteBindings(): Promise<
  ApiResponse<RouteAdminBinding[]>
> {
  const res = await api.get(`${adminPrefix}/bindings`)
  return res.data
}

export async function createRouteBinding(
  binding: RouteBinding
): Promise<ApiResponse<RouteBinding>> {
  const res = await api.post(`${adminPrefix}/bindings`, binding)
  return res.data
}

export async function updateRouteBinding(
  binding: RouteBinding
): Promise<ApiResponse<RouteBinding>> {
  const res = await api.put(`${adminPrefix}/bindings/${binding.id}`, binding)
  return res.data
}

export async function deleteRouteBinding(
  id: number
): Promise<ApiResponse<null>> {
  const res = await api.delete(`${adminPrefix}/bindings/${id}`)
  return res.data
}

export async function getRouteHealth(): Promise<
  ApiResponse<RouteHealthSnapshot[]>
> {
  const res = await api.get(`${adminPrefix}/health`)
  return res.data
}

export async function resetRouteHealth(
  targetId = 0,
  model = ''
): Promise<ApiResponse<null>> {
  const res = await api.post(`${adminPrefix}/health/reset`, {
    target_id: targetId,
    model,
  })
  return res.data
}
