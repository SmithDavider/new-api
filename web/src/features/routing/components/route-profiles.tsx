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
  ArrowDown,
  ArrowUp,
  Plus,
  Route as RouteIcon,
  Trash2,
} from 'lucide-react'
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
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getChannels } from '@/features/channels/api'
import type { Channel } from '@/features/channels/types'

import {
  createRouteProfile,
  deleteRouteProfile,
  getRouteProfiles,
  getRouteSettings,
  updateRouteProfile,
} from '../api'
import type { RouteGlobalSetting, RouteProfile, RouteTarget } from '../types'

type EditableTarget = Omit<RouteTarget, 'model_mapping' | 'channels'> & {
  model_mapping_text: string
  channel_ids: number[]
}

type EditableProfile = Omit<RouteProfile, 'targets'> & {
  targets: EditableTarget[]
}

function splitLines(value: string): string[] {
  return value
    .split('\n')
    .map((item) => item.trim())
    .filter(Boolean)
}

function mappingToText(mapping: Record<string, string>): string {
  return Object.keys(mapping).length > 0
    ? JSON.stringify(mapping, null, 2)
    : '{}'
}

function toEditable(profile: RouteProfile): EditableProfile {
  return {
    ...profile,
    targets: profile.targets.map((target) => ({
      ...target,
      model_mapping_text: mappingToText(target.model_mapping),
      channel_ids: target.channels.map((channel) => channel.channel_id),
    })),
  }
}

function createBlankTarget(index: number): EditableTarget {
  return {
    id: 0,
    profile_id: 0,
    name: '',
    description: '',
    sort_order: index + 1,
    enabled: true,
    model_mapping_text: '{}',
    channel_ids: [],
  }
}

function createBlankProfile(
  setting?: RouteGlobalSetting | null
): EditableProfile {
  return {
    id: 0,
    name: '',
    description: '',
    enabled: true,
    model_regex: [],
    path_regex: [],
    user_agent_contains: [],
    circuit_failure_threshold: setting?.circuit_failure_threshold ?? 5,
    circuit_success_threshold: setting?.circuit_success_threshold ?? 1,
    circuit_timeout_seconds: setting?.circuit_timeout_seconds ?? 60,
    created_time: 0,
    updated_time: 0,
    targets: [createBlankTarget(0)],
  }
}

function parseMapping(text: string): Record<string, string> {
  const parsed = JSON.parse(text || '{}') as unknown
  if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') {
    throw new Error('mapping must be an object')
  }
  const result: Record<string, string> = {}
  for (const [key, value] of Object.entries(parsed)) {
    if (typeof value !== 'string') {
      throw new Error('mapping values must be strings')
    }
    if (key.trim() && value.trim()) result[key.trim()] = value.trim()
  }
  return result
}

export function RouteProfilesPanel() {
  const { t } = useTranslation()
  const [profiles, setProfiles] = useState<RouteProfile[]>([])
  const [channels, setChannels] = useState<Channel[]>([])
  const [loading, setLoading] = useState(true)
  const [defaults, setDefaults] = useState<RouteGlobalSetting | null>(null)
  const [editing, setEditing] = useState<EditableProfile | null>(null)
  const [deleting, setDeleting] = useState<RouteProfile | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [profileResponse, channelResponse, settingResponse] =
        await Promise.all([
          getRouteProfiles(),
          getChannels({ p: 1, page_size: 1000 }),
          getRouteSettings(),
        ])
      if (profileResponse.success) setProfiles(profileResponse.data || [])
      if (channelResponse.success) {
        setChannels(channelResponse.data?.items || [])
      }
      if (settingResponse.success) {
        setDefaults(settingResponse.data || null)
      }
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const channelById = useMemo(
    () => new Map(channels.map((channel) => [channel.id, channel])),
    [channels]
  )

  const saveProfile = async () => {
    if (!editing) return
    if (!editing.name.trim()) {
      toast.error(t('Routing profile name is required'))
      return
    }
    if (editing.targets.length === 0) {
      toast.error(t('Add at least one line'))
      return
    }
    try {
      const payload: RouteProfile = {
        ...editing,
        targets: editing.targets.map((target, index) => ({
          id: target.id,
          profile_id: editing.id,
          name: target.name.trim(),
          description: target.description.trim(),
          sort_order: index + 1,
          enabled: target.enabled,
          model_mapping: parseMapping(target.model_mapping_text),
          channels: target.channel_ids.map((channelId) => ({
            id: 0,
            target_id: target.id,
            channel_id: channelId,
          })),
        })),
      }
      setBusy(true)
      const response = editing.id
        ? await updateRouteProfile(payload)
        : await createRouteProfile(payload)
      if (response.success) {
        toast.success(
          editing.id
            ? t('Routing profile updated')
            : t('Routing profile created')
        )
        setEditing(null)
        await load()
      }
    } catch (error) {
      toast.error(
        error instanceof Error
          ? t('Invalid model mapping JSON: {{error}}', {
              error: error.message,
            })
          : t('Invalid model mapping JSON')
      )
    } finally {
      setBusy(false)
    }
  }

  const confirmDelete = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      const response = await deleteRouteProfile(deleting.id)
      if (response.success) {
        toast.success(t('Routing profile deleted'))
        setDeleting(null)
        await load()
      }
    } finally {
      setBusy(false)
    }
  }

  const moveTarget = (index: number, offset: number) => {
    if (!editing) return
    const nextIndex = index + offset
    if (nextIndex < 0 || nextIndex >= editing.targets.length) return
    const targets = [...editing.targets]
    const [target] = targets.splice(index, 1)
    targets.splice(nextIndex, 0, target)
    setEditing({
      ...editing,
      targets: targets.map((item, itemIndex) => ({
        ...item,
        sort_order: itemIndex + 1,
      })),
    })
  }

  const removeTarget = (index: number) => {
    if (!editing || editing.targets.length <= 1) return
    setEditing({
      ...editing,
      targets: editing.targets
        .filter((_, itemIndex) => itemIndex !== index)
        .map((item, itemIndex) => ({ ...item, sort_order: itemIndex + 1 })),
    })
  }

  return (
    <div className='grid gap-4'>
      <div className='flex items-center justify-between gap-3'>
        <p className='text-muted-foreground max-w-2xl text-sm'>
          {t(
            'A routing profile matches requests and groups channels into user-visible lines. Users never see channel IDs or upstream keys.'
          )}
        </p>
        <Button
          size='sm'
          onClick={() => setEditing(createBlankProfile(defaults))}
        >
          <Plus className='size-4' />
          {t('New profile')}
        </Button>
      </div>

      {loading ? <Skeleton className='h-48 rounded-xl' /> : null}
      {!loading && profiles.length === 0 ? (
        <Card>
          <CardContent className='text-muted-foreground flex min-h-40 flex-col items-center justify-center gap-3 text-center text-sm'>
            <RouteIcon className='size-7' />
            {t('No routing profiles yet')}
          </CardContent>
        </Card>
      ) : null}
      {!loading && profiles.length > 0 ? (
        <div className='grid gap-3'>
          {profiles.map((profile) => (
            <Card key={profile.id} size='sm'>
              <CardHeader>
                <div className='flex flex-wrap items-start justify-between gap-3'>
                  <div className='min-w-0'>
                    <CardTitle className='flex flex-wrap items-center gap-2'>
                      {profile.name}
                      <Badge
                        variant={profile.enabled ? 'default' : 'secondary'}
                      >
                        {profile.enabled ? t('Enabled') : t('Disabled')}
                      </Badge>
                    </CardTitle>
                    {profile.description ? (
                      <CardDescription className='mt-1'>
                        {profile.description}
                      </CardDescription>
                    ) : null}
                  </div>
                  <div className='flex gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => setEditing(toEditable(profile))}
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='sm'
                      variant='ghost'
                      onClick={() => setDeleting(profile)}
                    >
                      <Trash2 className='size-4' />
                    </Button>
                  </div>
                </div>
              </CardHeader>
              <CardContent className='flex flex-wrap gap-2'>
                {profile.targets.map((target, index) => (
                  <Badge
                    key={target.id || `${target.name}-${index}`}
                    variant='outline'
                  >
                    {index + 1}. {target.name}
                    {!target.enabled ? ` (${t('Disabled')})` : ''}
                  </Badge>
                ))}
              </CardContent>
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
          title={
            editing.id ? t('Edit routing profile') : t('New routing profile')
          }
          description={t(
            'Configure request matching, lines, model mappings and circuit breaker thresholds.'
          )}
          contentClassName='sm:max-w-5xl'
          footer={
            <>
              <Button variant='outline' onClick={() => setEditing(null)}>
                {t('Cancel')}
              </Button>
              <Button disabled={busy} onClick={() => void saveProfile()}>
                {t('Save')}
              </Button>
            </>
          }
        >
          <div className='grid gap-6'>
            <div className='grid gap-4 md:grid-cols-2'>
              <div className='grid gap-2'>
                <Label htmlFor='route-profile-name'>{t('Name')}</Label>
                <Input
                  id='route-profile-name'
                  value={editing.name}
                  onChange={(event) =>
                    setEditing({ ...editing, name: event.target.value })
                  }
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='route-profile-description'>
                  {t('Description')}
                </Label>
                <Input
                  id='route-profile-description'
                  value={editing.description}
                  onChange={(event) =>
                    setEditing({ ...editing, description: event.target.value })
                  }
                />
              </div>
              <div className='flex items-center justify-between rounded-lg border px-3 py-2'>
                <div>
                  <div className='font-medium'>{t('Enabled')}</div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Disabled profiles are ignored at runtime.')}
                  </div>
                </div>
                <Switch
                  checked={editing.enabled}
                  onCheckedChange={(checked) =>
                    setEditing({ ...editing, enabled: checked })
                  }
                />
              </div>
              <div className='grid grid-cols-3 gap-2'>
                <div className='grid gap-1'>
                  <Label htmlFor='route-failure-threshold'>
                    {t('Failures')}
                  </Label>
                  <Input
                    id='route-failure-threshold'
                    type='number'
                    min={1}
                    value={editing.circuit_failure_threshold}
                    onChange={(event) =>
                      setEditing({
                        ...editing,
                        circuit_failure_threshold: Number(event.target.value),
                      })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label htmlFor='route-success-threshold'>
                    {t('Successes')}
                  </Label>
                  <Input
                    id='route-success-threshold'
                    type='number'
                    min={1}
                    value={editing.circuit_success_threshold}
                    onChange={(event) =>
                      setEditing({
                        ...editing,
                        circuit_success_threshold: Number(event.target.value),
                      })
                    }
                  />
                </div>
                <div className='grid gap-1'>
                  <Label htmlFor='route-timeout'>{t('Timeout (s)')}</Label>
                  <Input
                    id='route-timeout'
                    type='number'
                    min={1}
                    value={editing.circuit_timeout_seconds}
                    onChange={(event) =>
                      setEditing({
                        ...editing,
                        circuit_timeout_seconds: Number(event.target.value),
                      })
                    }
                  />
                </div>
              </div>
            </div>

            <div className='grid gap-4 md:grid-cols-3'>
              <div className='grid gap-2'>
                <Label htmlFor='route-model-regex'>
                  {t('Model regex (one per line)')}
                </Label>
                <Textarea
                  id='route-model-regex'
                  value={editing.model_regex.join('\n')}
                  onChange={(event) =>
                    setEditing({
                      ...editing,
                      model_regex: splitLines(event.target.value),
                    })
                  }
                  placeholder={'gpt-.*\nclaude-.*'}
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='route-path-regex'>
                  {t('Path regex (one per line)')}
                </Label>
                <Textarea
                  id='route-path-regex'
                  value={editing.path_regex.join('\n')}
                  onChange={(event) =>
                    setEditing({
                      ...editing,
                      path_regex: splitLines(event.target.value),
                    })
                  }
                  placeholder='/v1/.*'
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='route-ua-contains'>
                  {t('User-Agent contains (one per line)')}
                </Label>
                <Textarea
                  id='route-ua-contains'
                  value={editing.user_agent_contains.join('\n')}
                  onChange={(event) =>
                    setEditing({
                      ...editing,
                      user_agent_contains: splitLines(event.target.value),
                    })
                  }
                  placeholder={'ClaudeCode\nCodex'}
                />
              </div>
            </div>
            <p className='text-muted-foreground -mt-3 text-xs'>
              {t('Leave a matcher empty to match all requests.')}
            </p>

            <div className='grid gap-3'>
              <div className='flex items-center justify-between'>
                <div>
                  <div className='font-medium'>{t('Lines')}</div>
                  <div className='text-muted-foreground text-xs'>
                    {t(
                      'The first line is the default; later lines are used for automatic failover.'
                    )}
                  </div>
                </div>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() =>
                    setEditing({
                      ...editing,
                      targets: [
                        ...editing.targets,
                        createBlankTarget(editing.targets.length),
                      ],
                    })
                  }
                >
                  <Plus className='size-4' />
                  {t('Add line')}
                </Button>
              </div>

              {editing.targets.map((target, index) => (
                <div
                  key={target.id > 0 ? target.id : `new-${target.sort_order}`}
                  className='grid gap-4 rounded-xl border p-4'
                >
                  <div className='flex flex-wrap items-start justify-between gap-3'>
                    <div className='flex items-center gap-3'>
                      <Badge variant='secondary'>{index + 1}</Badge>
                      <div>
                        <div className='font-medium'>{t('Line')}</div>
                        <div className='text-muted-foreground text-xs'>
                          {t(
                            'Channels inside one line still use normal priorities, weights and multi-key rotation.'
                          )}
                        </div>
                      </div>
                    </div>
                    <div className='flex items-center gap-3'>
                      <div className='flex items-center gap-2 text-sm'>
                        {t('Enabled')}
                        <Switch
                          checked={target.enabled}
                          onCheckedChange={(checked) => {
                            const targets = [...editing.targets]
                            targets[index] = { ...target, enabled: checked }
                            setEditing({ ...editing, targets })
                          }}
                        />
                      </div>
                      <Button
                        size='icon-sm'
                        variant='ghost'
                        disabled={index === 0}
                        aria-label={t('Move line up')}
                        onClick={() => moveTarget(index, -1)}
                      >
                        <ArrowUp className='size-4' />
                      </Button>
                      <Button
                        size='icon-sm'
                        variant='ghost'
                        disabled={index === editing.targets.length - 1}
                        aria-label={t('Move line down')}
                        onClick={() => moveTarget(index, 1)}
                      >
                        <ArrowDown className='size-4' />
                      </Button>
                      <Button
                        size='icon-sm'
                        variant='ghost'
                        disabled={editing.targets.length <= 1}
                        aria-label={t('Remove line')}
                        onClick={() => removeTarget(index)}
                      >
                        <Trash2 className='size-4' />
                      </Button>
                    </div>
                  </div>

                  <div className='grid gap-4 md:grid-cols-2'>
                    <div className='grid gap-2'>
                      <Label htmlFor={`route-target-name-${index}`}>
                        {t('Line name')}
                      </Label>
                      <Input
                        id={`route-target-name-${index}`}
                        value={target.name}
                        onChange={(event) => {
                          const targets = [...editing.targets]
                          targets[index] = {
                            ...target,
                            name: event.target.value,
                          }
                          setEditing({ ...editing, targets })
                        }}
                        placeholder={t('OpenAI official')}
                      />
                    </div>
                    <div className='grid gap-2'>
                      <Label htmlFor={`route-target-description-${index}`}>
                        {t('Description')}
                      </Label>
                      <Input
                        id={`route-target-description-${index}`}
                        value={target.description}
                        onChange={(event) => {
                          const targets = [...editing.targets]
                          targets[index] = {
                            ...target,
                            description: event.target.value,
                          }
                          setEditing({ ...editing, targets })
                        }}
                      />
                    </div>
                    <div className='grid gap-2 md:col-span-2'>
                      <Label htmlFor={`route-target-mapping-${index}`}>
                        {t('Model mapping (client model → upstream model)')}
                      </Label>
                      <Textarea
                        id={`route-target-mapping-${index}`}
                        className='font-mono text-xs'
                        value={target.model_mapping_text}
                        onChange={(event) => {
                          const targets = [...editing.targets]
                          targets[index] = {
                            ...target,
                            model_mapping_text: event.target.value,
                          }
                          setEditing({ ...editing, targets })
                        }}
                      />
                    </div>
                    <div className='grid gap-2 md:col-span-2'>
                      <Label>{t('Channels')}</Label>
                      <div className='grid max-h-44 gap-1 overflow-y-auto rounded-lg border p-2 md:grid-cols-2'>
                        {channels.map((channel) => {
                          const checked = target.channel_ids.includes(
                            channel.id
                          )
                          return (
                            <label
                              key={channel.id}
                              className='hover:bg-muted/60 flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm'
                            >
                              <Checkbox
                                checked={checked}
                                onCheckedChange={(value) => {
                                  const nextIds = value
                                    ? [...target.channel_ids, channel.id]
                                    : target.channel_ids.filter(
                                        (id) => id !== channel.id
                                      )
                                  const targets = [...editing.targets]
                                  targets[index] = {
                                    ...target,
                                    channel_ids: nextIds,
                                  }
                                  setEditing({ ...editing, targets })
                                }}
                              />
                              <span className='min-w-0 flex-1 truncate'>
                                #{channel.id} · {channel.name}
                              </span>
                              <Badge
                                variant={
                                  channel.status === 1 ? 'outline' : 'secondary'
                                }
                              >
                                {channel.status === 1
                                  ? t('Enabled')
                                  : t('Disabled')}
                              </Badge>
                            </label>
                          )
                        })}
                      </div>
                      {target.channel_ids.length > 0 ? (
                        <div className='text-muted-foreground flex flex-wrap gap-1 text-xs'>
                          {target.channel_ids.map((channelId) => (
                            <Badge key={channelId} variant='outline'>
                              {channelById.get(channelId)?.name ||
                                `#${channelId}`}
                            </Badge>
                          ))}
                        </div>
                      ) : (
                        <p className='text-destructive text-xs'>
                          {t('Select at least one channel for this line.')}
                        </p>
                      )}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </Dialog>
      ) : null}

      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
        title={t('Delete routing profile')}
        desc={t('Profiles still referenced by a binding cannot be deleted.')}
        confirmText={t('Delete')}
        destructive
        isLoading={busy}
        handleConfirm={() => void confirmDelete()}
      />
    </div>
  )
}
