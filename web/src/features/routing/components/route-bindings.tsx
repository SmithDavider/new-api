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
import { Plus, Trash2, Users } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'

import {
  createRouteBinding,
  deleteRouteBinding,
  getRouteBindings,
  getRouteProfiles,
  getRouteSettings,
  updateRouteBinding,
} from '../api'
import type {
  RouteAdminBinding,
  RouteBinding,
  RouteGlobalSetting,
  RouteProfile,
  RouteScopeOption,
  RouteScopeType,
} from '../types'
import { RouteScopeCombobox } from './route-scope-combobox'

type EditableBinding = RouteBinding & {
  scope_name?: string
  scope_meta?: string
}

function scopeLabelKey(scope: RouteScopeType): string {
  switch (scope) {
    case 'token':
      return 'API Key'
    case 'user':
      return 'User'
    case 'group':
      return 'Group'
    case 'global':
      return 'Global'
  }
}

function routeScopeIdLabelKey(scope: RouteScopeType): string {
  if (scope === 'group') return 'Group name'
  if (scope === 'global') return 'Scope'
  if (scope === 'user') return 'User'
  return 'API Key'
}

function blankBinding(defaultFailover = false): EditableBinding {
  return {
    id: 0,
    profile_id: 0,
    scope_type: 'token',
    scope_id: '',
    scope_name: '',
    scope_meta: '',
    active_target_id: 0,
    previous_target_id: 0,
    failover_enabled: defaultFailover,
    enabled: true,
    allow_owner_switch: true,
    version: 0,
    created_time: 0,
    updated_time: 0,
  }
}

function bindingScopeTitle(
  binding: RouteAdminBinding | EditableBinding,
  t: (key: string) => string
): string {
  if (binding.scope_type === 'global') return t('All users')
  return `${t(scopeLabelKey(binding.scope_type))}: ${binding.scope_name || binding.scope_id}`
}

export function RouteBindingsPanel() {
  const { t } = useTranslation()
  const [bindings, setBindings] = useState<RouteAdminBinding[]>([])
  const [profiles, setProfiles] = useState<RouteProfile[]>([])
  const [loading, setLoading] = useState(true)
  const [defaults, setDefaults] = useState<RouteGlobalSetting | null>(null)
  const [editing, setEditing] = useState<EditableBinding | null>(null)
  const [deleting, setDeleting] = useState<RouteAdminBinding | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [bindingResponse, profileResponse, settingResponse] =
        await Promise.all([
          getRouteBindings(),
          getRouteProfiles(),
          getRouteSettings(),
        ])
      if (bindingResponse.success) setBindings(bindingResponse.data || [])
      if (profileResponse.success) setProfiles(profileResponse.data || [])
      if (settingResponse.success) setDefaults(settingResponse.data || null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const selectedProfile = useMemo(
    () => profiles.find((profile) => profile.id === editing?.profile_id),
    [editing?.profile_id, profiles]
  )

  const openCreate = () => {
    const firstProfile = profiles.find((profile) => profile.enabled)
    const firstTarget = firstProfile?.targets.find((target) => target.enabled)
    setEditing({
      ...blankBinding(defaults?.failover_default),
      profile_id: firstProfile?.id || 0,
      active_target_id: firstTarget?.id || 0,
    })
  }

  const handleProfileChange = (profileId: number) => {
    if (!editing) return
    const profile = profiles.find((item) => item.id === profileId)
    const target = profile?.targets.find((item) => item.enabled)
    setEditing({
      ...editing,
      profile_id: profileId,
      active_target_id: target?.id || 0,
    })
  }

  const save = async () => {
    if (!editing) return
    if (!editing.profile_id) {
      toast.error(t('Select a routing profile'))
      return
    }
    if (!editing.scope_id.trim()) {
      toast.error(t('Binding target is required'))
      return
    }
    setBusy(true)
    try {
      const response = editing.id
        ? await updateRouteBinding(editing)
        : await createRouteBinding(editing)
      if (response.success) {
        toast.success(
          editing.id ? t('Route binding updated') : t('Route binding created')
        )
        setEditing(null)
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  const confirmDelete = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      const response = await deleteRouteBinding(deleting.id)
      if (response.success) {
        toast.success(t('Route binding deleted'))
        setDeleting(null)
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className='grid gap-4'>
      <div className='flex items-center justify-between gap-3'>
        <p className='text-muted-foreground max-w-2xl text-sm'>
          {t(
            'Bind a routing profile to an API key, user, group or global scope. Token bindings have the highest priority and can be switched by their owner when allowed.'
          )}
        </p>
        <Button size='sm' disabled={profiles.length === 0} onClick={openCreate}>
          <Plus className='size-4' />
          {t('New binding')}
        </Button>
      </div>

      {loading ? <Skeleton className='h-48 rounded-xl' /> : null}
      {!loading && bindings.length === 0 ? (
        <Card>
          <CardContent className='text-muted-foreground flex min-h-40 flex-col items-center justify-center gap-3 text-center text-sm'>
            <Users className='size-7' />
            {t('No route bindings yet')}
          </CardContent>
        </Card>
      ) : null}
      {!loading && bindings.length > 0 ? (
        <div className='grid gap-3'>
          {bindings.map((binding) => (
            <Card key={binding.id} size='sm'>
              <CardHeader>
                <div className='flex flex-wrap items-start justify-between gap-3'>
                  <div>
                    <CardTitle className='flex flex-wrap items-center gap-2'>
                      {bindingScopeTitle(binding, t)}
                      <Badge
                        variant={binding.enabled ? 'default' : 'secondary'}
                      >
                        {binding.enabled ? t('Enabled') : t('Disabled')}
                      </Badge>
                      {binding.affected_tokens > 1 ? (
                        <Badge variant='warning'>
                          {t('Affects {{count}} keys', {
                            count: binding.affected_tokens,
                          })}
                        </Badge>
                      ) : null}
                    </CardTitle>
                    <CardDescription className='mt-1'>
                      {binding.profile_name} · {t('Current line')}:{' '}
                      {binding.active_target_name || '-'} ·{' '}
                      {binding.failover_enabled
                        ? t('Automatic failover on')
                        : t('Automatic failover off')}
                      {binding.scope_meta ? (
                        <span className='mt-0.5 block'>
                          {binding.scope_meta}
                        </span>
                      ) : null}
                    </CardDescription>
                  </div>
                  <div className='flex gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setEditing({ ...binding, id: binding.id })}
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='sm'
                      variant='ghost'
                      onClick={() => setDeleting(binding)}
                    >
                      <Trash2 className='size-4' />
                    </Button>
                  </div>
                </div>
              </CardHeader>
            </Card>
          ))}
        </div>
      ) : null}

      {editing ? (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null)
          }}
          title={editing.id ? t('Edit route binding') : t('New route binding')}
          contentClassName='sm:max-w-2xl'
          footer={
            <>
              <Button variant='outline' onClick={() => setEditing(null)}>
                {t('Cancel')}
              </Button>
              <Button disabled={busy} onClick={() => void save()}>
                {t('Save')}
              </Button>
            </>
          }
        >
          <div className='grid gap-4'>
            <div className='grid gap-2'>
              <Label htmlFor='route-binding-profile'>
                {t('Routing profile')}
              </Label>
              <NativeSelect
                id='route-binding-profile'
                className='w-full'
                value={editing.profile_id}
                onChange={(event) =>
                  handleProfileChange(Number(event.target.value))
                }
              >
                <NativeSelectOption value={0}>
                  {t('Select…')}
                </NativeSelectOption>
                {profiles.map((profile) => (
                  <NativeSelectOption key={profile.id} value={profile.id}>
                    {profile.name}
                    {!profile.enabled ? ` (${t('Disabled')})` : ''}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>

            <div className='grid gap-4 sm:grid-cols-2'>
              <div className='grid gap-2'>
                <Label htmlFor='route-binding-scope'>
                  {t('Binding scope')}
                </Label>
                <NativeSelect
                  id='route-binding-scope'
                  className='w-full'
                  value={editing.scope_type}
                  onChange={(event) => {
                    const scope = event.target.value as RouteScopeType
                    setEditing({
                      ...editing,
                      scope_type: scope,
                      scope_id: scope === 'global' ? '*' : '',
                      scope_name: '',
                      scope_meta: '',
                    })
                  }}
                >
                  <NativeSelectOption value='token'>
                    {t('API Key')}
                  </NativeSelectOption>
                  <NativeSelectOption value='user'>
                    {t('User')}
                  </NativeSelectOption>
                  <NativeSelectOption value='group'>
                    {t('Group')}
                  </NativeSelectOption>
                  <NativeSelectOption value='global'>
                    {t('Global')}
                  </NativeSelectOption>
                </NativeSelect>
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='route-binding-scope-id'>
                  {t(routeScopeIdLabelKey(editing.scope_type))}
                </Label>
                {editing.scope_type === 'global' ? (
                  <div className='text-muted-foreground flex min-h-10 items-center rounded-lg border px-3 text-sm'>
                    {t('All users')} (*)
                  </div>
                ) : (
                  <>
                    <RouteScopeCombobox
                      id='route-binding-scope-id'
                      scopeType={editing.scope_type}
                      value={editing.scope_id}
                      selectedLabel={editing.scope_name}
                      selectedDescription={editing.scope_meta}
                      onChange={(option: RouteScopeOption) =>
                        setEditing({
                          ...editing,
                          scope_id: option.value,
                          scope_name: option.label,
                          scope_meta: option.description,
                        })
                      }
                    />
                    <p className='text-muted-foreground text-xs'>
                      {t('Search by name or ID')}
                    </p>
                  </>
                )}
              </div>
            </div>

            <div className='grid gap-2'>
              <Label htmlFor='route-binding-target'>{t('Current line')}</Label>
              <NativeSelect
                id='route-binding-target'
                className='w-full'
                value={editing.active_target_id}
                onChange={(event) =>
                  setEditing({
                    ...editing,
                    active_target_id: Number(event.target.value),
                  })
                }
              >
                <NativeSelectOption value={0}>
                  {t('Select…')}
                </NativeSelectOption>
                {selectedProfile?.targets.map((target) => (
                  <NativeSelectOption key={target.id} value={target.id}>
                    {target.name}
                    {!target.enabled ? ` (${t('Disabled')})` : ''}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>

            <div className='grid gap-3 sm:grid-cols-3'>
              <label className='flex items-center justify-between gap-3 rounded-lg border px-3 py-2'>
                <span className='text-sm'>{t('Enabled')}</span>
                <Switch
                  checked={editing.enabled}
                  onCheckedChange={(checked) =>
                    setEditing({ ...editing, enabled: checked })
                  }
                />
              </label>
              <label className='flex items-center justify-between gap-3 rounded-lg border px-3 py-2'>
                <span className='text-sm'>{t('Automatic failover')}</span>
                <Switch
                  checked={editing.failover_enabled}
                  onCheckedChange={(checked) =>
                    setEditing({ ...editing, failover_enabled: checked })
                  }
                />
              </label>
              <label className='flex items-center justify-between gap-3 rounded-lg border px-3 py-2'>
                <span className='text-sm'>{t('Owner can switch')}</span>
                <Switch
                  checked={editing.allow_owner_switch}
                  onCheckedChange={(checked) =>
                    setEditing({ ...editing, allow_owner_switch: checked })
                  }
                />
              </label>
            </div>
          </div>
        </Dialog>
      ) : null}

      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
        title={t('Delete route binding')}
        desc={t('The API key or scope will stop using this routing profile.')}
        confirmText={t('Delete')}
        destructive
        isLoading={busy}
        handleConfirm={() => void confirmDelete()}
      />
    </div>
  )
}
