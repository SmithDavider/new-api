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
import { Plus, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { JsonCodeEditor } from '@/components/json-code-editor'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Textarea } from '@/components/ui/textarea'

import { SettingsSwitchField } from '../../components/settings-form-layout'
import { RULE_TEMPLATES } from './constants'
import type { AffinityRule, KeySource } from './types'

type KeySourceRow = KeySource & {
  rowId: string
}

const KEY_SOURCE_TYPES = [
  'context_int',
  'context_string',
  'request_header',
  'gjson',
] as const

const CONTEXT_KEY_PRESETS = [
  'id',
  'token_id',
  'token_key',
  'token_group',
  'group',
  'username',
  'user_group',
  'user_email',
  'specific_channel_id',
]

const SESSION_VALUE_MODES = [
  'affinity_key_hmac',
  'client_header_hmac',
  'fixed',
] as const

const SESSION_VALUE_MODE_LABEL_KEYS: Record<
  (typeof SESSION_VALUE_MODES)[number],
  string
> = {
  affinity_key_hmac: 'Affinity Key hash (recommended)',
  client_header_hmac: 'Client header hash',
  fixed: 'Fixed value (compatibility)',
}

const SESSION_FALLBACK_MODES = ['request_uuid', 'fixed'] as const

const SESSION_FALLBACK_MODE_LABEL_KEYS: Record<
  (typeof SESSION_FALLBACK_MODES)[number],
  string
> = {
  request_uuid: 'Per-request UUID (recommended)',
  fixed: 'Fixed value (compatibility)',
}

const RULE_FORM_ID = 'channel-affinity-rule-form'

interface RuleFormValues {
  name: string
  model_regex_text: string
  path_regex_text: string
  user_agent_include_text: string
  value_regex: string
  ttl_seconds: number
  skip_retry_on_failure: boolean
  include_using_group: boolean
  include_model_name: boolean
  include_rule_name: boolean
  param_override_template_json: string
  session_header_enabled: boolean
  session_header: string
  session_value_mode: 'affinity_key_hmac' | 'client_header_hmac' | 'fixed'
  session_fallback_mode: 'request_uuid' | 'fixed'
  session_tenant_scope: boolean
  preserve_client_header: boolean
  session_fixed_value: string
}

function normalizeStringList(text: string): string[] {
  return text
    .split('\n')
    .map((s) => s.trim())
    .filter((s) => s.length > 0)
}

function normalizeKeySource(src: Partial<KeySource>): KeySource {
  const type = (src?.type || 'gjson') as KeySource['type']
  if (type === 'gjson') return { type, key: '', path: src?.path || '' }
  return { type, key: src?.key || '', path: '' }
}

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  rule: AffinityRule | null
  onSave: (rule: AffinityRule) => boolean | Promise<boolean> | void
  templateKey?: string | null
}

export function RuleEditorDialog(props: Props) {
  const { t } = useTranslation()
  const isEdit = !!props.rule?.name
  const nextKeySourceRowId = useRef(0)
  const createKeySourceRow = (source?: Partial<KeySource>): KeySourceRow => ({
    ...normalizeKeySource(source ?? { type: 'gjson', path: '' }),
    rowId: String(nextKeySourceRowId.current++),
  })
  const [keySources, setKeySources] = useState<KeySourceRow[]>(() => [
    createKeySourceRow(),
  ])
  const [advancedOpen, setAdvancedOpen] = useState(false)
  const [sessionAdvancedOpen, setSessionAdvancedOpen] = useState(false)
  const [saving, setSaving] = useState(false)

  const form = useForm<RuleFormValues>({
    defaultValues: {
      name: '',
      model_regex_text: '',
      path_regex_text: '',
      user_agent_include_text: '',
      value_regex: '',
      ttl_seconds: 0,
      skip_retry_on_failure: false,
      include_using_group: true,
      include_model_name: false,
      include_rule_name: true,
      param_override_template_json: '',
      session_header_enabled: false,
      session_header: 'x-opencode-session',
      session_value_mode: 'affinity_key_hmac',
      session_fallback_mode: 'request_uuid',
      session_tenant_scope: true,
      preserve_client_header: false,
      session_fixed_value: 'newapi-opencode-fallback',
    },
  })
  const paramOverrideTemplateField = form.register(
    'param_override_template_json'
  )

  const resetFromRule = (r: Partial<AffinityRule>) => {
    form.reset({
      name: r.name || '',
      model_regex_text: (r.model_regex || []).join('\n'),
      path_regex_text: (r.path_regex || []).join('\n'),
      user_agent_include_text: (r.user_agent_include || []).join('\n'),
      value_regex: r.value_regex || '',
      ttl_seconds: r.ttl_seconds || 0,
      skip_retry_on_failure: !!r.skip_retry_on_failure,
      include_using_group: r.include_using_group ?? true,
      include_model_name: !!r.include_model_name,
      include_rule_name: r.include_rule_name ?? true,
      param_override_template_json: r.param_override_template
        ? JSON.stringify(r.param_override_template, null, 2)
        : '',
      session_header_enabled: !!r.session_header,
      session_header: r.session_header || 'x-opencode-session',
      session_value_mode: r.session_value_mode || 'affinity_key_hmac',
      session_fallback_mode: r.session_fallback_mode || 'request_uuid',
      session_tenant_scope: r.session_tenant_scope ?? true,
      preserve_client_header: !!r.preserve_client_header,
      session_fixed_value: r.session_fixed_value || 'newapi-opencode-fallback',
    })
    const sources = (r.key_sources || []).map(normalizeKeySource)
    setKeySources(
      sources.length > 0
        ? sources.map(createKeySourceRow)
        : [createKeySourceRow()]
    )
    if (r.param_override_template) setAdvancedOpen(true)
  }

  useEffect(() => {
    if (!props.open) return
    setSaving(false)

    if (props.rule) {
      resetFromRule(props.rule)
    } else if (props.templateKey && RULE_TEMPLATES[props.templateKey]) {
      resetFromRule(RULE_TEMPLATES[props.templateKey])
    } else {
      form.reset({
        name: '',
        model_regex_text: '',
        path_regex_text: '',
        user_agent_include_text: '',
        value_regex: '',
        ttl_seconds: 0,
        skip_retry_on_failure: false,
        include_using_group: true,
        include_model_name: false,
        include_rule_name: true,
        param_override_template_json: '',
        session_header_enabled: false,
        session_header: 'x-opencode-session',
        session_value_mode: 'affinity_key_hmac',
        session_fallback_mode: 'request_uuid',
        session_tenant_scope: true,
        preserve_client_header: false,
        session_fixed_value: 'newapi-opencode-fallback',
      })
      setKeySources([createKeySourceRow()])
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.open, props.rule, props.templateKey])

  const handleSave = async (values: RuleFormValues) => {
    const modelRegex = normalizeStringList(values.model_regex_text)
    if (modelRegex.length === 0) {
      toast.error(t('At least one model regex pattern is required'))
      return
    }

    const validKeySources = keySources
      .map(normalizeKeySource)
      .filter((s) => s.type && (s.type === 'gjson' ? s.path : s.key))
    if (validKeySources.length === 0) {
      toast.error(t('At least one valid key source is required'))
      return
    }

    let paramTemplate: Record<string, unknown> | null = null
    if (values.param_override_template_json.trim()) {
      try {
        const parsed = JSON.parse(values.param_override_template_json)
        if (
          typeof parsed !== 'object' ||
          Array.isArray(parsed) ||
          parsed === null
        ) {
          toast.error(t('Parameter override template must be a JSON object'))
          return
        }
        paramTemplate = parsed
      } catch {
        toast.error(t('Invalid JSON in parameter override template'))
        return
      }
    }

    const sessionHeader = (values.session_header || '').trim().toLowerCase()
    const sessionFixedValue = (values.session_fixed_value || '').trim()
    const needsFixedValue =
      values.session_header_enabled &&
      (values.session_value_mode === 'fixed' ||
        values.session_fallback_mode === 'fixed')
    if (values.session_header_enabled && !sessionHeader) {
      toast.error(t('Session header name is required'))
      return
    }
    if (needsFixedValue && !sessionFixedValue) {
      toast.error(t('Session fixed value is required'))
      return
    }

    const rule: AffinityRule = {
      id: props.rule?.id,
      name: values.name.trim(),
      model_regex: modelRegex,
      path_regex: normalizeStringList(values.path_regex_text),
      user_agent_include: normalizeStringList(values.user_agent_include_text),
      key_sources: validKeySources,
      value_regex: values.value_regex.trim(),
      ttl_seconds: Number(values.ttl_seconds || 0),
      skip_retry_on_failure: values.skip_retry_on_failure,
      include_using_group: values.include_using_group,
      include_model_name: values.include_model_name,
      include_rule_name: values.include_rule_name,
      param_override_template: paramTemplate,
      ...(values.session_header_enabled
        ? {
            session_header: sessionHeader,
            session_value_mode: values.session_value_mode,
            session_fallback_mode: values.session_fallback_mode,
            session_tenant_scope: values.session_tenant_scope,
            preserve_client_header: values.preserve_client_header,
            session_fixed_value: needsFixedValue
              ? sessionFixedValue
              : undefined,
          }
        : {}),
    }

    setSaving(true)
    try {
      const result = await props.onSave(rule)
      if (result === false) return
      props.onOpenChange(false)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={isEdit ? t('Edit Rule') : t('Add Rule')}
      contentClassName='max-w-2xl'
      contentHeight='auto'
      bodyClassName='pr-2'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={saving}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={RULE_FORM_ID} disabled={saving}>
            {saving ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <form
        id={RULE_FORM_ID}
        onSubmit={form.handleSubmit(handleSave)}
        className='min-w-0 space-y-4 overflow-x-clip'
      >
        <div className='grid gap-1.5'>
          <Label>{t('Name')} *</Label>
          <Input
            placeholder='prefer-by-conversation-id'
            {...form.register('name', { required: true })}
          />
        </div>

        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='grid gap-1.5'>
            <Label>{t('Model Regex (one per line)')} *</Label>
            <Textarea
              rows={4}
              placeholder={'^gpt-4o.*$\n^claude-3.*$'}
              {...form.register('model_regex_text', { required: true })}
            />
          </div>
          <div className='grid gap-1.5'>
            <Label>{t('Path Regex (one per line)')}</Label>
            <Textarea
              rows={4}
              placeholder='/v1/chat/completions'
              {...form.register('path_regex_text')}
            />
          </div>
        </div>

        <SettingsSwitchField
          checked={form.watch('skip_retry_on_failure')}
          onCheckedChange={(v) => form.setValue('skip_retry_on_failure', v)}
          label={t('Skip retry on failure')}
        />

        <Separator />

        {/* Key Sources */}
        <div>
          <div className='mb-2 flex items-center justify-between'>
            <Label>{t('Key Sources')}</Label>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() =>
                setKeySources((prev) => [...prev, createKeySourceRow()])
              }
            >
              <Plus className='mr-1 h-3 w-3' />
              {t('Add')}
            </Button>
          </div>
          <p className='text-muted-foreground mb-2 text-xs'>
            {t('Common Keys')}: {CONTEXT_KEY_PRESETS.join(', ')}
          </p>
          <div className='space-y-2'>
            {keySources.map((src, idx) => (
              <div
                key={src.rowId}
                className='flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center'
              >
                <Select
                  items={KEY_SOURCE_TYPES.map((t) => ({ value: t, label: t }))}
                  value={src.type}
                  onValueChange={(v) => {
                    if (v === null) return
                    const next = [...keySources]
                    next[idx] = {
                      ...normalizeKeySource({
                        ...src,
                        type: v as KeySource['type'],
                      }),
                      rowId: src.rowId,
                    }
                    setKeySources(next)
                  }}
                >
                  <SelectTrigger className='w-full sm:w-[160px]'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {KEY_SOURCE_TYPES.map((t) => (
                        <SelectItem key={t} value={t}>
                          {t}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <Input
                  className='min-w-0 flex-1'
                  placeholder={
                    src.type === 'gjson'
                      ? 'metadata.conversation_id'
                      : 'user_id'
                  }
                  value={src.type === 'gjson' ? src.path || '' : src.key || ''}
                  onChange={(e) => {
                    const next = [...keySources]
                    if (src.type === 'gjson') {
                      next[idx] = { ...src, path: e.target.value }
                    } else {
                      next[idx] = { ...src, key: e.target.value }
                    }
                    setKeySources(next)
                  }}
                />
                <Button
                  type='button'
                  variant='ghost'
                  size='icon'
                  onClick={() =>
                    setKeySources((prev) => prev.filter((_, i) => i !== idx))
                  }
                >
                  <Trash2 className='h-4 w-4' />
                </Button>
              </div>
            ))}
          </div>
        </div>

        <Separator />

        <div className='space-y-3 rounded-lg border p-3'>
          <SettingsSwitchField
            checked={form.watch('session_header_enabled')}
            onCheckedChange={(v) => form.setValue('session_header_enabled', v)}
            label={t('Enable session header isolation')}
            description={t(
              'Generate a stable upstream session header per conversation, isolated by user and API key.'
            )}
            className='py-0'
          />

          {form.watch('session_header_enabled') && (
            <div className='space-y-3'>
              <div className='grid gap-3 sm:grid-cols-2'>
                <div className='grid gap-1.5'>
                  <Label>{t('Session header name')}</Label>
                  <Input
                    placeholder='x-opencode-session'
                    {...form.register('session_header')}
                  />
                </div>
                <div className='grid gap-1.5'>
                  <Label>{t('Session value source')}</Label>
                  <Select
                    items={SESSION_VALUE_MODES.map((mode) => ({
                      value: mode,
                      label: t(SESSION_VALUE_MODE_LABEL_KEYS[mode]),
                    }))}
                    value={form.watch('session_value_mode')}
                    onValueChange={(v) => {
                      if (v === null) return
                      form.setValue(
                        'session_value_mode',
                        v as RuleFormValues['session_value_mode']
                      )
                    }}
                  >
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {SESSION_VALUE_MODES.map((mode) => (
                          <SelectItem key={mode} value={mode}>
                            {t(SESSION_VALUE_MODE_LABEL_KEYS[mode])}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </div>
              </div>

              {form.watch('session_value_mode') !== 'fixed' && (
                <div className='grid gap-1.5'>
                  <Label>{t('When no stable session key is available')}</Label>
                  <Select
                    items={SESSION_FALLBACK_MODES.map((mode) => ({
                      value: mode,
                      label: t(SESSION_FALLBACK_MODE_LABEL_KEYS[mode]),
                    }))}
                    value={form.watch('session_fallback_mode')}
                    onValueChange={(v) => {
                      if (v === null) return
                      form.setValue(
                        'session_fallback_mode',
                        v as RuleFormValues['session_fallback_mode']
                      )
                    }}
                  >
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {SESSION_FALLBACK_MODES.map((mode) => (
                          <SelectItem key={mode} value={mode}>
                            {t(SESSION_FALLBACK_MODE_LABEL_KEYS[mode])}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </div>
              )}

              {(form.watch('session_value_mode') === 'fixed' ||
                form.watch('session_fallback_mode') === 'fixed') && (
                <>
                  <div className='grid gap-1.5'>
                    <Label>{t('Session fixed value')}</Label>
                    <Input
                      placeholder='newapi-opencode-fallback'
                      {...form.register('session_fixed_value')}
                    />
                  </div>
                  <Alert variant='destructive'>
                    <AlertDescription className='text-xs'>
                      {t(
                        'Fixed values make requests without a stable session key share one upstream session. Use only for compatibility.'
                      )}
                    </AlertDescription>
                  </Alert>
                </>
              )}

              <Collapsible
                open={sessionAdvancedOpen}
                onOpenChange={setSessionAdvancedOpen}
              >
                <CollapsibleTrigger
                  render={
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      className='px-0'
                    />
                  }
                >
                  {sessionAdvancedOpen ? '▼' : '▶'}{' '}
                  {t('Session advanced options')}
                </CollapsibleTrigger>
                <CollapsibleContent className='space-y-3 pt-2'>
                  <SettingsSwitchField
                    checked={form.watch('session_tenant_scope')}
                    onCheckedChange={(v) =>
                      form.setValue('session_tenant_scope', v)
                    }
                    label={t('Tenant namespace')}
                    description={t(
                      'Mix user ID, API key ID and rule name into the hash so different users cannot share a session.'
                    )}
                    className='py-0'
                  />
                  <SettingsSwitchField
                    checked={form.watch('preserve_client_header')}
                    onCheckedChange={(v) =>
                      form.setValue('preserve_client_header', v)
                    }
                    label={t('Preserve client header value')}
                    description={t(
                      'Only enable for trusted clients. Otherwise client-provided session headers are tenant-scoped and hashed.'
                    )}
                    className='py-0'
                  />
                </CollapsibleContent>
              </Collapsible>
            </div>
          )}
        </div>

        <Separator />

        {/* Advanced */}
        <Collapsible open={advancedOpen} onOpenChange={setAdvancedOpen}>
          <CollapsibleTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                className='w-full justify-start'
              />
            }
          >
            {advancedOpen ? '▼' : '▶'} {t('Advanced Settings')}
          </CollapsibleTrigger>
          <CollapsibleContent className='space-y-3 pt-2'>
            <div className='grid gap-1.5'>
              <Label>{t('User-Agent include (one per line)')}</Label>
              <Textarea
                rows={3}
                placeholder='curl&#10;PostmanRuntime'
                {...form.register('user_agent_include_text')}
              />
            </div>

            <div className='grid gap-3 sm:grid-cols-2'>
              <div className='grid gap-1.5'>
                <Label>{t('Value Regex')}</Label>
                <Input
                  placeholder='^[-0-9A-Za-z._:]{1,128}$'
                  {...form.register('value_regex')}
                />
              </div>
              <div className='grid gap-1.5'>
                <Label>{t('TTL (seconds, 0 = default)')}</Label>
                <Input
                  type='number'
                  min={0}
                  {...form.register('ttl_seconds')}
                />
              </div>
            </div>

            <div className='grid gap-1.5'>
              <Label htmlFor='channel-affinity-param-override-template'>
                {t('Parameter Override Template (JSON)')}
              </Label>
              <JsonCodeEditor
                id='channel-affinity-param-override-template'
                value={form.watch('param_override_template_json') || ''}
                onChange={(value) =>
                  form.setValue('param_override_template_json', value, {
                    shouldDirty: true,
                  })
                }
                name={paramOverrideTemplateField.name}
                onBlur={() => {
                  void paramOverrideTemplateField.onBlur({
                    target: {
                      name: paramOverrideTemplateField.name,
                      value: form.getValues('param_override_template_json'),
                    },
                    type: 'blur',
                  })
                }}
                textareaRef={paramOverrideTemplateField.ref}
                placeholder='{"operations": [...]}'
                heightClassName='h-40 min-h-40 max-h-40'
              />
            </div>

            <div className='grid gap-3 sm:grid-cols-3'>
              <SettingsSwitchField
                checked={form.watch('include_using_group')}
                onCheckedChange={(v) => form.setValue('include_using_group', v)}
                label={t('Include Group')}
                className='py-0'
              />
              <SettingsSwitchField
                checked={form.watch('include_model_name')}
                onCheckedChange={(v) => form.setValue('include_model_name', v)}
                label={t('Include Model')}
                className='py-0'
              />
              <SettingsSwitchField
                checked={form.watch('include_rule_name')}
                onCheckedChange={(v) => form.setValue('include_rule_name', v)}
                label={t('Include Rule Name')}
                className='py-0'
              />
            </div>
          </CollapsibleContent>
        </Collapsible>
      </form>
    </Dialog>
  )
}
