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
import { Check, Clock3 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

import type { RouteHealthState, RouteTargetOption } from '../types'

type RouteSwitchDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  targets: RouteTargetOption[]
  currentTargetId: number
  busy?: boolean
  onConfirm: (targetId: number) => Promise<void> | void
}

export function RouteSwitchDialog(props: RouteSwitchDialogProps) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState(props.currentTargetId)
  const [forceUnhealthy, setForceUnhealthy] = useState(false)

  useEffect(() => {
    if (props.open) {
      setSelected(props.currentTargetId)
      setForceUnhealthy(false)
    }
  }, [props.currentTargetId, props.open])

  const selectedTarget = props.targets.find((target) => target.id === selected)
  const canConfirm =
    Boolean(selectedTarget) &&
    selected !== props.currentTargetId &&
    (Boolean(selectedTarget?.healthy) || forceUnhealthy)

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Switch line')}
      description={t('The change takes effect on the next request.')}
      contentClassName='sm:max-w-xl'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button
            disabled={!canConfirm || props.busy}
            onClick={() => {
              if (selectedTarget) void props.onConfirm(selectedTarget.id)
            }}
          >
            {t('Confirm switch')}
          </Button>
        </>
      }
    >
      <div className='grid gap-2'>
        {props.targets.map((target) => {
          const active = selected === target.id
          return (
            <button
              key={target.id}
              type='button'
              aria-pressed={active}
              className={cn(
                'hover:bg-muted/60 flex w-full items-start gap-3 rounded-xl border p-3 text-left transition-colors',
                active && 'border-primary bg-primary/5'
              )}
              onClick={() => {
                setSelected(target.id)
                setForceUnhealthy(false)
              }}
            >
              <span
                className={cn(
                  'mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border',
                  active && 'border-primary bg-primary text-primary-foreground'
                )}
              >
                {active ? <Check className='size-3' /> : null}
              </span>
              <span className='min-w-0 flex-1'>
                <span className='flex flex-wrap items-center gap-2'>
                  <span className='font-medium'>{target.name}</span>
                  {target.current ? (
                    <Badge variant='secondary'>{t('Current line')}</Badge>
                  ) : null}
                  <RouteHealthBadge state={target.health_state} />
                </span>
                {target.description ? (
                  <span className='text-muted-foreground mt-1 block text-xs'>
                    {target.description}
                  </span>
                ) : null}
                <span className='text-muted-foreground mt-1 block text-xs'>
                  {target.supported_models.length > 0
                    ? t('Supported models: {{models}}', {
                        models: target.supported_models.join(', '),
                      })
                    : t('Uses the models supported by the underlying channel.')}
                </span>
                {target.circuit_open_until > 0 ? (
                  <span className='text-muted-foreground mt-1 flex items-center gap-1 text-xs'>
                    <Clock3 className='size-3' />
                    {t('Expected recovery: {{time}}', {
                      time: new Date(
                        target.circuit_open_until * 1000
                      ).toLocaleString(),
                    })}
                  </span>
                ) : null}
              </span>
            </button>
          )
        })}
      </div>
      {selectedTarget && !selectedTarget.healthy ? (
        <div className='mt-3 grid gap-2'>
          <p className='text-warning text-xs'>
            {t(
              'This line is currently in circuit breaker. Switching may still fail until it recovers.'
            )}
          </p>
          <label className='flex items-center gap-2 text-sm'>
            <Checkbox
              checked={forceUnhealthy}
              onCheckedChange={(checked) => setForceUnhealthy(checked === true)}
            />
            {t('Switch to this line anyway')}
          </label>
        </div>
      ) : null}
    </Dialog>
  )
}

function RouteHealthBadge({ state }: { state: RouteHealthState }) {
  const { t } = useTranslation()
  if (state === 'open') {
    return <Badge variant='destructive'>{t('Circuit open')}</Badge>
  }
  if (state === 'half_open') {
    return <Badge variant='warning'>{t('Recovering')}</Badge>
  }
  return <Badge variant='outline'>{t('Healthy')}</Badge>
}
