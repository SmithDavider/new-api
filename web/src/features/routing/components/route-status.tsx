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
import { RefreshCw, ShieldAlert } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'

import {
  getRouteEvents,
  getRouteHealth,
  getRouteProfiles,
  getRouteSettings,
  resetRouteHealth,
  updateRouteSettings,
} from '../api'
import type {
  RouteEvent,
  RouteGlobalSetting,
  RouteHealthSnapshot,
  RouteProfile,
} from '../types'

function routeHealthStateMeta(state: RouteHealthSnapshot['state']): {
  variant: 'destructive' | 'warning' | 'outline'
  labelKey: string
} {
  if (state === 'open') {
    return { variant: 'destructive', labelKey: 'Circuit open' }
  }
  if (state === 'half_open') {
    return { variant: 'warning', labelKey: 'Recovering' }
  }
  return { variant: 'outline', labelKey: 'Healthy' }
}

function routeEventOutcomeMeta(event: RouteEvent): {
  variant: 'outline' | 'destructive'
  labelKey: string
} {
  if (event.outcome === 'success') {
    return { variant: 'outline', labelKey: 'Success' }
  }
  if (event.failover || event.outcome === 'failover') {
    return { variant: 'destructive', labelKey: 'Failover' }
  }
  return { variant: 'destructive', labelKey: 'Error' }
}

export function RouteStatusPanel() {
  const { t } = useTranslation()
  const [setting, setSetting] = useState<RouteGlobalSetting | null>(null)
  const [health, setHealth] = useState<RouteHealthSnapshot[]>([])
  const [events, setEvents] = useState<RouteEvent[]>([])
  const [profiles, setProfiles] = useState<RouteProfile[]>([])
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    const [settingResponse, healthResponse, eventResponse, profileResponse] =
      await Promise.all([
        getRouteSettings(),
        getRouteHealth(),
        getRouteEvents(true, 80),
        getRouteProfiles(),
      ])
    if (settingResponse.success) setSetting(settingResponse.data || null)
    if (healthResponse.success) setHealth(healthResponse.data || [])
    if (eventResponse.success) setEvents(eventResponse.data || [])
    if (profileResponse.success) setProfiles(profileResponse.data || [])
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const targetNames = useMemo(() => {
    const names = new Map<number, string>()
    for (const profile of profiles) {
      for (const target of profile.targets) {
        names.set(target.id, target.name)
      }
    }
    return names
  }, [profiles])

  if (!setting) {
    return <div className='text-muted-foreground text-sm'>Loading…</div>
  }

  const saveSetting = async () => {
    setBusy(true)
    try {
      const response = await updateRouteSettings(setting)
      if (response.success) {
        toast.success(t('Route settings saved'))
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  const resetAllHealth = async () => {
    setBusy(true)
    try {
      const response = await resetRouteHealth()
      if (response.success) {
        toast.success(t('Circuit breaker state reset'))
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className='grid gap-4 xl:grid-cols-2'>
      <Card>
        <CardHeader>
          <CardTitle>{t('Global routing policy')}</CardTitle>
          <CardDescription>
            {t(
              'The master switch controls line routing for all keys. Prompt-cache affinity remains a separate feature.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='grid gap-4'>
          <label className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div>
              <div className='font-medium'>{t('Enable line routing')}</div>
              <div className='text-muted-foreground text-xs'>
                {t(
                  'When disabled, requests use the original new-api channel selection path.'
                )}
              </div>
            </div>
            <Switch
              checked={setting.enabled}
              onCheckedChange={(checked) =>
                setSetting({ ...setting, enabled: checked })
              }
            />
          </label>
          <label className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div>
              <div className='font-medium'>
                {t('Automatic failover by default')}
              </div>
              <div className='text-muted-foreground text-xs'>
                {t('Used when creating a new binding from the API.')}
              </div>
            </div>
            <Switch
              checked={setting.failover_default}
              onCheckedChange={(checked) =>
                setSetting({ ...setting, failover_default: checked })
              }
            />
          </label>
          <div className='grid grid-cols-3 gap-3'>
            <div className='grid gap-1'>
              <Label>{t('Failure threshold')}</Label>
              <Input
                type='number'
                min={1}
                value={setting.circuit_failure_threshold}
                onChange={(event) =>
                  setSetting({
                    ...setting,
                    circuit_failure_threshold: Number(event.target.value),
                  })
                }
              />
            </div>
            <div className='grid gap-1'>
              <Label>{t('Success threshold')}</Label>
              <Input
                type='number'
                min={1}
                value={setting.circuit_success_threshold}
                onChange={(event) =>
                  setSetting({
                    ...setting,
                    circuit_success_threshold: Number(event.target.value),
                  })
                }
              />
            </div>
            <div className='grid gap-1'>
              <Label>{t('Timeout (s)')}</Label>
              <Input
                type='number'
                min={1}
                value={setting.circuit_timeout_seconds}
                onChange={(event) =>
                  setSetting({
                    ...setting,
                    circuit_timeout_seconds: Number(event.target.value),
                  })
                }
              />
            </div>
          </div>
          <Button disabled={busy} onClick={() => void saveSetting()}>
            {t('Save')}
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className='flex items-start justify-between gap-3'>
            <div>
              <CardTitle>{t('Circuit breaker health')}</CardTitle>
              <CardDescription>
                {t(
                  'Health is tracked per line and model. Open lines are skipped until their recovery window.'
                )}
              </CardDescription>
            </div>
            <Button
              size='sm'
              variant='outline'
              disabled={busy}
              onClick={() => void resetAllHealth()}
            >
              <RefreshCw className='size-4' />
              {t('Reset all')}
            </Button>
          </div>
        </CardHeader>
        <CardContent className='grid gap-2'>
          {health.length === 0 ? (
            <div className='text-muted-foreground py-8 text-center text-sm'>
              {t('No circuit breaker events recorded')}
            </div>
          ) : (
            health.map((item) => {
              const healthMeta = routeHealthStateMeta(item.state)
              return (
                <div
                  key={`${item.target_id}-${item.model}`}
                  className='flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3 py-2'
                >
                  <div className='min-w-0'>
                    <div className='truncate font-medium'>
                      {targetNames.get(item.target_id) || `#${item.target_id}`}
                      <span className='text-muted-foreground font-normal'>
                        {' '}
                        · {item.model || t('All models')}
                      </span>
                    </div>
                    {item.last_error ? (
                      <div className='text-muted-foreground mt-0.5 max-w-xl truncate text-xs'>
                        {item.last_error}
                      </div>
                    ) : null}
                  </div>
                  <div className='flex items-center gap-2'>
                    <Badge variant={healthMeta.variant}>
                      {t(healthMeta.labelKey)}
                    </Badge>
                    <Button
                      size='sm'
                      variant='ghost'
                      onClick={() => {
                        void resetRouteHealth(item.target_id, item.model).then(
                          load
                        )
                      }}
                    >
                      {t('Reset')}
                    </Button>
                  </div>
                </div>
              )
            })
          )}
        </CardContent>
      </Card>

      <Card className='xl:col-span-2'>
        <CardHeader>
          <CardTitle className='flex items-center gap-2'>
            <ShieldAlert className='size-4' />
            {t('Recent route events')}
          </CardTitle>
          <CardDescription>
            {t(
              'Each upstream attempt records its selected line, latency, error class and whether it triggered failover.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {events.length === 0 ? (
            <div className='text-muted-foreground py-8 text-center text-sm'>
              {t('No route events yet')}
            </div>
          ) : (
            <div className='max-h-[34rem] overflow-auto rounded-lg border'>
              <table className='w-full min-w-[760px] text-left text-xs'>
                <thead className='bg-muted/50 sticky top-0'>
                  <tr>
                    <th className='px-3 py-2 font-medium'>{t('Time')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Key')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Line')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Model')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Attempt')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Result')}</th>
                    <th className='px-3 py-2 font-medium'>{t('Latency')}</th>
                  </tr>
                </thead>
                <tbody>
                  {events.map((event) => {
                    const outcomeMeta = routeEventOutcomeMeta(event)
                    return (
                      <tr key={event.id} className='border-t'>
                        <td className='px-3 py-2 whitespace-nowrap'>
                          {new Date(event.created_time * 1000).toLocaleString()}
                        </td>
                        <td className='px-3 py-2'>#{event.token_id}</td>
                        <td className='px-3 py-2'>
                          {event.target_name || '-'}
                        </td>
                        <td className='px-3 py-2 font-mono'>{event.model}</td>
                        <td className='px-3 py-2'>{event.attempt}</td>
                        <td className='px-3 py-2'>
                          <div className='flex flex-wrap gap-1'>
                            <Badge variant={outcomeMeta.variant}>
                              {t(outcomeMeta.labelKey)}
                            </Badge>
                            {event.cache_affinity ? (
                              <Badge variant='secondary'>
                                {t('Affinity hit')}
                              </Badge>
                            ) : null}
                            {event.stream_started ? (
                              <Badge variant='warning'>
                                {t('Stream started')}
                              </Badge>
                            ) : null}
                          </div>
                        </td>
                        <td className='px-3 py-2'>{event.latency_ms} ms</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
