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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Waypoints } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import {
  activateRouteBinding,
  getRouteOverview,
  updateRouteBindingFailover,
} from '../api'
import { RouteSwitchDialog } from './route-switch-dialog'

type ApiKeyRouteCellProps = {
  tokenId: number
}

export function ApiKeyRouteCell({ tokenId }: ApiKeyRouteCellProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const { data, isLoading } = useQuery({
    queryKey: ['route-overview'],
    queryFn: getRouteOverview,
    staleTime: 15_000,
  })

  const token = data?.data?.tokens.find((item) => item.token_id === tokenId)
  const binding = token?.binding

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['route-overview'] })
  }

  const handleActivate = async (targetId: number) => {
    if (!binding) return
    setBusy(true)
    try {
      const response = await activateRouteBinding(
        binding.id,
        targetId,
        binding.version
      )
      if (response.success) {
        toast.success(
          t('Line switched. It will take effect on the next request.')
        )
        setDialogOpen(false)
        await refresh()
      }
    } finally {
      setBusy(false)
    }
  }

  const handleFailover = async (enabled: boolean) => {
    if (!binding) return
    const response = await updateRouteBindingFailover(
      binding.id,
      enabled,
      binding.version
    )
    if (response.success) {
      toast.success(t('Automatic failover updated'))
      await refresh()
    }
  }

  if (isLoading) {
    return <span className='text-muted-foreground text-xs'>…</span>
  }

  if (!binding) {
    return (
      <span className='text-muted-foreground text-xs'>{t('Not bound')}</span>
    )
  }

  const activeTarget = binding.targets.find(
    (target) => target.id === binding.active_target_id
  )

  return (
    <div className='flex min-w-0 items-center gap-1.5'>
      <Button
        variant='ghost'
        size='sm'
        className='h-7 min-w-0 flex-1 justify-start px-1.5'
        disabled={!binding.can_switch}
        onClick={() => setDialogOpen(true)}
      >
        <Waypoints className='text-primary size-3.5 shrink-0' />
        <span className='truncate'>{binding.active_target_name}</span>
        {activeTarget?.health_state === 'open' ? (
          <Badge variant='destructive' className='shrink-0 px-1.5'>
            {t('Circuit open')}
          </Badge>
        ) : null}
      </Button>
      <Tooltip>
        <TooltipTrigger
          render={
            <span className='flex shrink-0 cursor-default items-center gap-1' />
          }
        >
          <span className='text-muted-foreground text-[10px]'>{t('Auto')}</span>
          <Switch
            size='sm'
            checked={binding.failover_enabled}
            disabled={!binding.can_switch}
            aria-label={
              binding.failover_enabled
                ? t('Automatic failover on')
                : t('Automatic failover off')
            }
            onCheckedChange={(checked) => void handleFailover(checked)}
          />
        </TooltipTrigger>
        <TooltipContent>
          {binding.failover_enabled
            ? t('Automatic failover on')
            : t('Automatic failover off')}
        </TooltipContent>
      </Tooltip>
      <RouteSwitchDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        targets={binding.targets}
        currentTargetId={binding.active_target_id}
        busy={busy}
        onConfirm={handleActivate}
      />
    </div>
  )
}
