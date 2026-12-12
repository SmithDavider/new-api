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
import {
  KeyRound,
  Route as RouteIcon,
  ShieldCheck,
  Waypoints,
} from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'

import {
  activateRouteBinding,
  getRouteOverview,
  updateRouteBindingFailover,
} from '../api'
import type { RouteTokenOverview } from '../types'
import { RouteSwitchDialog } from './route-switch-dialog'

export function RouteOverviewPanel() {
  const { t } = useTranslation()
  const [loading, setLoading] = useState(true)
  const [tokens, setTokens] = useState<RouteTokenOverview[]>([])
  const [enabled, setEnabled] = useState(false)
  const [switching, setSwitching] = useState<RouteTokenOverview | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const response = await getRouteOverview()
      if (response.success && response.data) {
        setEnabled(response.data.enabled)
        setTokens(response.data.tokens)
      }
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const handleActivate = async (targetId: number) => {
    if (!switching?.binding) return
    setBusy(true)
    try {
      const response = await activateRouteBinding(
        switching.binding.id,
        targetId,
        switching.binding.version
      )
      if (response.success) {
        toast.success(
          t('Line switched. It will take effect on the next request.')
        )
        setSwitching(null)
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  const handleFailover = async (token: RouteTokenOverview, value: boolean) => {
    if (!token.binding) return
    const response = await updateRouteBindingFailover(
      token.binding.id,
      value,
      token.binding.version
    )
    if (response.success) {
      toast.success(t('Automatic failover updated'))
      await load()
    }
  }

  if (loading) {
    return (
      <div className='grid gap-4 md:grid-cols-2'>
        {['route-overview-skeleton-1', 'route-overview-skeleton-2'].map(
          (id) => (
            <Skeleton key={id} className='h-56 rounded-xl' />
          )
        )}
      </div>
    )
  }

  return (
    <div className='grid gap-4'>
      {!enabled ? (
        <Alert>
          <ShieldCheck />
          <AlertTitle>{t('Line routing is not enabled')}</AlertTitle>
          <AlertDescription>
            {t(
              'An administrator must enable routing before lines can be switched. Existing client requests are unaffected.'
            )}
          </AlertDescription>
        </Alert>
      ) : null}

      {tokens.length === 0 ? (
        <Card>
          <CardContent className='text-muted-foreground flex min-h-40 flex-col items-center justify-center gap-3 text-center text-sm'>
            <KeyRound className='size-7' />
            {t(
              'Create an API key first, then an administrator can bind it to a routing profile.'
            )}
          </CardContent>
        </Card>
      ) : null}

      <div className='grid gap-4 xl:grid-cols-2'>
        {tokens.map((token) => {
          const binding = token.binding
          return (
            <Card key={token.token_id} className='gap-3'>
              <CardHeader className='border-b'>
                <div className='flex min-w-0 items-start justify-between gap-3'>
                  <div className='min-w-0'>
                    <CardTitle className='flex min-w-0 items-center gap-2'>
                      <KeyRound className='text-muted-foreground size-4 shrink-0' />
                      <span className='truncate'>{token.token_name}</span>
                    </CardTitle>
                    <CardDescription className='mt-1'>
                      {t('Key ID')}: {token.token_id}
                      {token.token_group
                        ? ` · ${t('Group')}: ${token.token_group}`
                        : ''}
                    </CardDescription>
                  </div>
                  {binding ? (
                    <Badge variant={token.inherited ? 'secondary' : 'outline'}>
                      {token.inherited
                        ? t('Inherited binding')
                        : t('Key binding')}
                    </Badge>
                  ) : null}
                </div>
              </CardHeader>
              <CardContent className='grid gap-3'>
                {binding ? (
                  <>
                    <div className='flex flex-wrap items-center justify-between gap-3'>
                      <div>
                        <div className='text-muted-foreground text-xs'>
                          {t('Current line')}
                        </div>
                        <div className='mt-1 flex items-center gap-2 font-medium'>
                          <Waypoints className='text-primary size-4' />
                          {binding.active_target_name}
                          {binding.targets.find(
                            (target) => target.id === binding.active_target_id
                          )?.health_state === 'open' ? (
                            <Badge variant='destructive'>
                              {t('Circuit open')}
                            </Badge>
                          ) : (
                            <Badge variant='outline'>{t('Healthy')}</Badge>
                          )}
                        </div>
                      </div>
                      <Button
                        size='sm'
                        disabled={!binding.can_switch}
                        onClick={() => setSwitching(token)}
                      >
                        <RouteIcon className='size-4' />
                        {t('Switch line')}
                      </Button>
                    </div>
                    <div className='bg-muted/40 flex items-center justify-between gap-4 rounded-lg px-3 py-2'>
                      <div>
                        <div className='font-medium'>
                          {t('Automatic failover')}
                        </div>
                        <div className='text-muted-foreground text-xs'>
                          {t(
                            'Use the next healthy line when the current line fails.'
                          )}
                        </div>
                      </div>
                      <Switch
                        checked={binding.failover_enabled}
                        disabled={!binding.can_switch}
                        onCheckedChange={(checked) =>
                          void handleFailover(token, checked)
                        }
                      />
                    </div>
                    <div className='text-muted-foreground text-xs'>
                      {t('Routing profile')}: {binding.profile_name}
                    </div>
                  </>
                ) : (
                  <div className='text-muted-foreground flex min-h-24 items-center justify-center text-center text-sm'>
                    {t('This API key is not bound to a routing profile.')}
                  </div>
                )}
              </CardContent>
            </Card>
          )
        })}
      </div>

      {switching?.binding ? (
        <RouteSwitchDialog
          open={Boolean(switching)}
          onOpenChange={(open) => {
            if (!open) setSwitching(null)
          }}
          targets={switching.binding.targets}
          currentTargetId={switching.binding.active_target_id}
          busy={busy}
          onConfirm={handleActivate}
        />
      ) : null}
    </div>
  )
}
