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
  ChevronDown,
  Edit,
  FileText,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react'
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { JsonCodeEditor } from '@/components/json-code-editor'
import { StatusBadge, StatusBadgeList } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { FormDirtyIndicator } from '../../components/form-dirty-indicator'
import { FormNavigationGuard } from '../../components/form-navigation-guard'
import { SettingsSwitchField } from '../../components/settings-form-layout'
import { SettingsPageFormActions } from '../../components/settings-page-context'
import { SettingsSection } from '../../components/settings-section'
import { useUpdateOption } from '../../hooks/use-update-option'
import { getCacheStats, clearAllCache, clearRuleCache } from './api'
import { RULE_TEMPLATES, cloneTemplate, makeUniqueName } from './constants'
import { RuleEditorDialog } from './rule-editor-dialog'
import type { AffinityRule, CacheStats, ChannelAffinitySettings } from './types'

function parseRules(jsonStr: string): AffinityRule[] {
  try {
    const arr = JSON.parse(jsonStr || '[]')
    if (!Array.isArray(arr)) return []
    return arr.map(
      (r: Record<string, unknown>, i: number) =>
        ({ id: i, ...r }) as AffinityRule
    )
  } catch {
    return []
  }
}

function RuleBadgeList(props: { items: string[] }) {
  return (
    <StatusBadgeList
      items={props.items}
      max={2}
      getKey={(item) => item}
      renderItem={(item) => (
        <StatusBadge
          label={item}
          variant='neutral'
          size='sm'
          copyable={false}
        />
      )}
    />
  )
}

function RuleSessionHeaderBadge(props: { rule: AffinityRule }) {
  const { t } = useTranslation()
  const header = (props.rule.session_header || '').trim()
  if (!header) {
    return (
      <StatusBadge
        label={t('Off')}
        variant='neutral'
        size='sm'
        copyable={false}
      />
    )
  }

  const valueMode = props.rule.session_value_mode || 'affinity_key_hmac'
  const fallbackMode = props.rule.session_fallback_mode || 'request_uuid'
  let suffix = t('HMAC')
  if (valueMode === 'client_header_hmac') {
    suffix = t('Header HMAC')
  } else if (valueMode === 'fixed') {
    suffix = t('Fixed')
  } else if (fallbackMode === 'fixed') {
    suffix = `${t('HMAC')} / ${t('Fixed')}`
  }

  const danger = valueMode === 'fixed' || fallbackMode === 'fixed'
  return (
    <StatusBadge
      label={`${header} · ${suffix}`}
      variant={danger ? 'warning' : 'neutral'}
      size='sm'
      copyable={false}
    />
  )
}

function ChannelAffinityConfirmDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  desc: ReactNode
  handleConfirm: () => void
  destructive?: boolean
  isSaving?: boolean
}) {
  const { t } = useTranslation()

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={props.title}
      contentClassName='sm:max-w-md'
      contentHeight='auto'
      bodyClassName='flex items-start'
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.isSaving}
          >
            {t('Cancel')}
          </Button>
          <Button
            variant={props.destructive ? 'destructive' : 'default'}
            onClick={props.handleConfirm}
            disabled={props.isSaving}
          >
            {props.isSaving ? t('Saving...') : t('Continue')}
          </Button>
        </>
      }
    >
      <div className='text-muted-foreground text-sm'>{props.desc}</div>
    </Dialog>
  )
}

function serializeRules(rules: AffinityRule[]): string {
  return JSON.stringify(rules.map(({ id: _, ...rest }) => rest))
}

function prettyRulesJson(rules: AffinityRule[]): string {
  return JSON.stringify(
    rules.map(({ id: _, ...rest }) => rest),
    null,
    2
  )
}

function canonicalRulesJson(raw: string): string | null {
  try {
    const parsed = JSON.parse(raw || '[]')
    if (!Array.isArray(parsed)) return null
    return JSON.stringify(parsed)
  } catch {
    return null
  }
}

interface Props {
  defaultValues: ChannelAffinitySettings
}

type RuleDraftOverride = {
  rules?: AffinityRule[]
  rulesJson?: string
}

export function ChannelAffinitySection(props: Props) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const [enabled, setEnabled] = useState(
    props.defaultValues['channel_affinity_setting.enabled']
  )
  const [switchOnSuccess, setSwitchOnSuccess] = useState(
    props.defaultValues['channel_affinity_setting.switch_on_success']
  )
  const [keepOnChannelDisabled, setKeepOnChannelDisabled] = useState(
    props.defaultValues['channel_affinity_setting.keep_on_channel_disabled']
  )
  const [maxEntries, setMaxEntries] = useState(
    props.defaultValues['channel_affinity_setting.max_entries']
  )
  const [defaultTtl, setDefaultTtl] = useState(
    props.defaultValues['channel_affinity_setting.default_ttl_seconds']
  )
  const [rules, setRules] = useState<AffinityRule[]>(() =>
    parseRules(props.defaultValues['channel_affinity_setting.rules'])
  )

  const [editMode, setEditMode] = useState<'visual' | 'json'>('visual')
  const [jsonText, setJsonText] = useState(() =>
    prettyRulesJson(
      parseRules(props.defaultValues['channel_affinity_setting.rules'])
    )
  )
  const [cacheStats, setCacheStats] = useState<CacheStats | null>(null)
  const [cacheLoading, setCacheLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [advancedOpen, setAdvancedOpen] = useState(false)

  const [ruleEditorOpen, setRuleEditorOpen] = useState(false)
  const [editingRule, setEditingRule] = useState<AffinityRule | null>(null)
  const [ruleTemplateKey, setRuleTemplateKey] = useState<string | null>(null)
  const [clearAllDialogOpen, setClearAllDialogOpen] = useState(false)
  const [clearRuleName, setClearRuleName] = useState<string | null>(null)
  const [fillTemplateDialogOpen, setFillTemplateDialogOpen] = useState(false)
  const [deleteRuleIndex, setDeleteRuleIndex] = useState<number | null>(null)

  const previousDefaultsRef = useRef(props.defaultValues)
  useEffect(() => {
    const previous = previousDefaultsRef.current
    const next = props.defaultValues

    if (
      next['channel_affinity_setting.enabled'] !==
      previous['channel_affinity_setting.enabled']
    ) {
      setEnabled(next['channel_affinity_setting.enabled'])
    }
    if (
      next['channel_affinity_setting.switch_on_success'] !==
      previous['channel_affinity_setting.switch_on_success']
    ) {
      setSwitchOnSuccess(next['channel_affinity_setting.switch_on_success'])
    }
    if (
      next['channel_affinity_setting.keep_on_channel_disabled'] !==
      previous['channel_affinity_setting.keep_on_channel_disabled']
    ) {
      setKeepOnChannelDisabled(
        next['channel_affinity_setting.keep_on_channel_disabled']
      )
    }
    if (
      next['channel_affinity_setting.max_entries'] !==
      previous['channel_affinity_setting.max_entries']
    ) {
      setMaxEntries(next['channel_affinity_setting.max_entries'])
    }
    if (
      next['channel_affinity_setting.default_ttl_seconds'] !==
      previous['channel_affinity_setting.default_ttl_seconds']
    ) {
      setDefaultTtl(next['channel_affinity_setting.default_ttl_seconds'])
    }
    if (
      next['channel_affinity_setting.rules'] !==
      previous['channel_affinity_setting.rules']
    ) {
      const parsed = parseRules(next['channel_affinity_setting.rules'])
      setRules(parsed)
      setJsonText(prettyRulesJson(parsed))
    }

    previousDefaultsRef.current = next
  }, [props.defaultValues])

  const originalRulesJson = useMemo(
    () =>
      canonicalRulesJson(
        props.defaultValues['channel_affinity_setting.rules']
      ) ?? '[]',
    [props.defaultValues]
  )
  const draftRulesJson = useMemo(() => {
    if (editMode === 'json') {
      return canonicalRulesJson(jsonText) ?? jsonText.trim()
    }
    return serializeRules(rules)
  }, [editMode, jsonText, rules])
  const rulesDirty = draftRulesJson !== originalRulesJson
  const isDirty =
    rulesDirty ||
    enabled !== props.defaultValues['channel_affinity_setting.enabled'] ||
    switchOnSuccess !==
      props.defaultValues['channel_affinity_setting.switch_on_success'] ||
    keepOnChannelDisabled !==
      props.defaultValues[
        'channel_affinity_setting.keep_on_channel_disabled'
      ] ||
    maxEntries !==
      props.defaultValues['channel_affinity_setting.max_entries'] ||
    defaultTtl !==
      props.defaultValues['channel_affinity_setting.default_ttl_seconds']
  const sessionIsolationRuleCount = useMemo(
    () => rules.filter((rule) => (rule.session_header || '').trim()).length,
    [rules]
  )

  const refreshCache = useCallback(async () => {
    setCacheLoading(true)
    try {
      const res = await getCacheStats()
      if (res.success) setCacheStats(res.data || null)
    } catch {
      toast.error(t('Failed to refresh cache stats'))
    } finally {
      setCacheLoading(false)
    }
  }, [t])

  useEffect(() => {
    refreshCache()
  }, [refreshCache])

  const resolveRulesJson = useCallback(
    (override?: RuleDraftOverride): string | null => {
      if (override?.rulesJson !== undefined) return override.rulesJson
      if (override?.rules) return serializeRules(override.rules)
      if (editMode === 'json') {
        try {
          const parsed = JSON.parse(jsonText)
          if (!Array.isArray(parsed)) {
            toast.error(t('Rules JSON must be an array'))
            return null
          }
          return JSON.stringify(parsed)
        } catch {
          toast.error(t('Invalid rules JSON format'))
          return null
        }
      }
      return serializeRules(rules)
    },
    [editMode, jsonText, rules, t]
  )

  const persistDraft = useCallback(
    async (
      override?: RuleDraftOverride,
      options?: { rulesOnly?: boolean }
    ): Promise<boolean> => {
      const rulesJson = resolveRulesJson(override)
      if (rulesJson === null) return false

      const updates: { key: string; value: string }[] = []

      if (
        !options?.rulesOnly &&
        enabled !== props.defaultValues['channel_affinity_setting.enabled']
      ) {
        updates.push({
          key: 'channel_affinity_setting.enabled',
          value: String(enabled),
        })
      }
      if (
        !options?.rulesOnly &&
        switchOnSuccess !==
          props.defaultValues['channel_affinity_setting.switch_on_success']
      ) {
        updates.push({
          key: 'channel_affinity_setting.switch_on_success',
          value: String(switchOnSuccess),
        })
      }
      if (
        !options?.rulesOnly &&
        keepOnChannelDisabled !==
          props.defaultValues[
            'channel_affinity_setting.keep_on_channel_disabled'
          ]
      ) {
        updates.push({
          key: 'channel_affinity_setting.keep_on_channel_disabled',
          value: String(keepOnChannelDisabled),
        })
      }
      if (
        !options?.rulesOnly &&
        maxEntries !==
          props.defaultValues['channel_affinity_setting.max_entries']
      ) {
        updates.push({
          key: 'channel_affinity_setting.max_entries',
          value: String(maxEntries),
        })
      }
      if (
        !options?.rulesOnly &&
        defaultTtl !==
          props.defaultValues['channel_affinity_setting.default_ttl_seconds']
      ) {
        updates.push({
          key: 'channel_affinity_setting.default_ttl_seconds',
          value: String(defaultTtl),
        })
      }
      if (rulesJson !== originalRulesJson) {
        updates.push({
          key: 'channel_affinity_setting.rules',
          value: rulesJson,
        })
      }

      if (updates.length === 0) {
        toast.info(t('No changes to save'))
        return true
      }

      setSaving(true)
      try {
        for (const update of updates) {
          const response = await updateOption.mutateAsync(update)
          if (!response.success) return false
        }

        if (override?.rules) {
          setRules(override.rules)
          setJsonText(prettyRulesJson(override.rules))
        } else if (override?.rulesJson !== undefined) {
          const parsed = parseRules(override.rulesJson)
          setRules(parsed)
          setJsonText(prettyRulesJson(parsed))
        } else if (editMode === 'json') {
          const parsed = parseRules(rulesJson)
          setRules(parsed)
          setJsonText(prettyRulesJson(parsed))
        }
        return true
      } catch {
        return false
      } finally {
        setSaving(false)
      }
    },
    [
      defaultTtl,
      editMode,
      enabled,
      keepOnChannelDisabled,
      maxEntries,
      originalRulesJson,
      props.defaultValues,
      resolveRulesJson,
      switchOnSuccess,
      t,
      updateOption,
    ]
  )

  const appendCliTemplates = async () => {
    const existingNames = new Set(
      rules.map((r) => (r.name || '').trim()).filter((x) => x.length > 0)
    )

    const templates = Object.values(RULE_TEMPLATES).map((tpl) => {
      const base = cloneTemplate(tpl)
      const name = makeUniqueName(existingNames, tpl.name)
      existingNames.add(name)
      return { ...base, name }
    })

    const nextRules = [...rules, ...templates].map((r, idx) => ({
      ...r,
      id: idx,
    }))
    if (await persistDraft({ rules: nextRules }, { rulesOnly: true })) {
      toast.success(t('Templates appended'))
      setFillTemplateDialogOpen(false)
    }
  }

  const handleFillTemplates = () => {
    if (rules.length === 0) {
      void appendCliTemplates()
    } else {
      setFillTemplateDialogOpen(true)
    }
  }

  const handleSave = () => {
    void persistDraft()
  }

  const handleRuleSave = async (rule: AffinityRule): Promise<boolean> => {
    const existIdx = rules.findIndex(
      (r) => r.id === rule.id || (rule.name && r.name === editingRule?.name)
    )
    let nextRules: AffinityRule[]
    if (existIdx >= 0) {
      nextRules = [...rules]
      nextRules[existIdx] = { ...rule, id: existIdx }
    } else {
      nextRules = [...rules, { ...rule, id: rules.length }]
    }

    const ok = await persistDraft({ rules: nextRules }, { rulesOnly: true })
    if (ok) setEditingRule(null)
    return ok
  }

  const handleDeleteRule = async () => {
    if (deleteRuleIndex === null) return
    const nextRules = rules
      .filter((_, i) => i !== deleteRuleIndex)
      .map((r, i) => ({ ...r, id: i }))
    if (await persistDraft({ rules: nextRules }, { rulesOnly: true })) {
      setDeleteRuleIndex(null)
    }
  }

  const resetDraft = () => {
    setEnabled(props.defaultValues['channel_affinity_setting.enabled'])
    setSwitchOnSuccess(
      props.defaultValues['channel_affinity_setting.switch_on_success']
    )
    setKeepOnChannelDisabled(
      props.defaultValues['channel_affinity_setting.keep_on_channel_disabled']
    )
    setMaxEntries(props.defaultValues['channel_affinity_setting.max_entries'])
    setDefaultTtl(
      props.defaultValues['channel_affinity_setting.default_ttl_seconds']
    )
    const parsed = parseRules(
      props.defaultValues['channel_affinity_setting.rules']
    )
    setRules(parsed)
    setJsonText(prettyRulesJson(parsed))
    setEditingRule(null)
  }

  const handleClearAll = async () => {
    const res = await clearAllCache()
    if (res.success) {
      toast.success(t('Cleared'))
      refreshCache()
    }
    setClearAllDialogOpen(false)
  }

  const handleClearRule = async () => {
    if (!clearRuleName) return
    const res = await clearRuleCache(clearRuleName)
    if (res.success) {
      toast.success(t('Cleared'))
      refreshCache()
    }
    setClearRuleName(null)
  }

  const switchToJsonMode = () => {
    setJsonText(prettyRulesJson(rules))
    setEditMode('json')
  }

  const switchToVisualMode = () => {
    try {
      const parsed = JSON.parse(jsonText)
      if (!Array.isArray(parsed)) {
        toast.error(t('Rules JSON must be an array'))
        return
      }
      setRules(
        parsed.map(
          (r: Record<string, unknown>, i: number) =>
            ({ id: i, ...r }) as AffinityRule
        )
      )
      setEditMode('visual')
    } catch {
      toast.error(t('Invalid rules JSON format'))
    }
  }

  return (
    <>
      <SettingsPageFormActions
        onSave={handleSave}
        onReset={resetDraft}
        isSaving={saving || updateOption.isPending}
        isSaveDisabled={!isDirty}
        isResetDisabled={!isDirty}
      />
      <FormDirtyIndicator isDirty={isDirty} />
      <FormNavigationGuard when={isDirty} />

      <SettingsSection title={t('Prompt Cache Routing')}>
        <Alert>
          <AlertDescription className='text-xs'>
            {t(
              'Automatically keeps the same channel and upstream key for each prompt-cache session. This improves upstream prompt cache hit rates without extra session configuration.'
            )}
          </AlertDescription>
        </Alert>

        <div className='space-y-4 rounded-lg border p-4'>
          <SettingsSwitchField
            checked={enabled}
            onCheckedChange={setEnabled}
            label={t('Enable prompt cache routing')}
            description={t(
              'Uses channel and Key dual-level stickiness with automatic success rebinding.'
            )}
            className='py-0'
          />
          <SettingsSwitchField
            checked={switchOnSuccess}
            onCheckedChange={setSwitchOnSuccess}
            label={t('Switch affinity on success')}
            description={t(
              'If the affinity channel fails and retry succeeds on another channel, update affinity to the successful channel.'
            )}
            className='py-0'
          />

          <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-3'>
            <div className='text-muted-foreground flex flex-wrap items-center gap-2 text-xs'>
              <span className='rounded-full border px-2 py-1'>
                {t('Active bindings')}: {cacheStats?.total ?? '-'}
              </span>
              <span className='rounded-full border px-2 py-1'>
                {t('Cache Entries')}:{' '}
                {cacheStats
                  ? `${cacheStats.total} / ${cacheStats.cache_capacity}`
                  : '-'}
              </span>
              {rules.length > 0 && (
                <StatusBadge
                  label={`${t('Session isolation')}: ${sessionIsolationRuleCount}/${rules.length}`}
                  variant={
                    sessionIsolationRuleCount > 0 ? 'success' : 'warning'
                  }
                  size='sm'
                  copyable={false}
                />
              )}
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                variant='outline'
                size='sm'
                onClick={refreshCache}
                disabled={cacheLoading}
              >
                <RefreshCw
                  className={`mr-1 h-3 w-3 ${cacheLoading ? 'animate-spin' : ''}`}
                />
                {t('Refresh Cache')}
              </Button>
              <Button
                variant='destructive'
                size='sm'
                onClick={() => setClearAllDialogOpen(true)}
              >
                {t('Clear All Cache')}
              </Button>
            </div>
          </div>
        </div>

        {rules.length > 0 && sessionIsolationRuleCount === 0 && (
          <Alert variant='destructive'>
            <AlertDescription className='text-xs'>
              {t(
                'No rule has session header isolation enabled. Requests without a stable session key may still share the channel fixed session header.'
              )}
            </AlertDescription>
          </Alert>
        )}

        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='text-sm font-medium'>
            {t('Rules')}{' '}
            <span className='text-muted-foreground'>({rules.length})</span>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant={editMode === 'visual' ? 'default' : 'outline'}
              size='sm'
              onClick={editMode === 'json' ? switchToVisualMode : undefined}
            >
              {t('Visual')}
            </Button>
            <Button
              variant={editMode === 'json' ? 'default' : 'outline'}
              size='sm'
              onClick={editMode === 'visual' ? switchToJsonMode : undefined}
            >
              JSON
            </Button>
            {editMode === 'visual' && (
              <>
                <DropdownMenu>
                  <DropdownMenuTrigger
                    render={<Button variant='outline' size='sm' />}
                  >
                    <Plus className='mr-1 h-3 w-3' />
                    {t('Add Rule')}
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem
                      onClick={() => {
                        setEditingRule(null)
                        setRuleTemplateKey(null)
                        setRuleEditorOpen(true)
                      }}
                    >
                      {t('Blank Rule')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onClick={() => {
                        setEditingRule(null)
                        setRuleTemplateKey('codexCli')
                        setRuleEditorOpen(true)
                      }}
                    >
                      Codex CLI
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onClick={() => {
                        setEditingRule(null)
                        setRuleTemplateKey('claudeCli')
                        setRuleEditorOpen(true)
                      }}
                    >
                      Claude CLI
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
                <Button
                  variant='outline'
                  size='sm'
                  onClick={handleFillTemplates}
                >
                  <FileText className='mr-1 h-3 w-3' />
                  {t('Fill Templates')}
                </Button>
              </>
            )}
          </div>
        </div>

        {/* Rules Table or JSON Editor */}
        {editMode === 'visual' ? (
          <StaticDataTable
            tableClassName='min-w-max'
            data={rules}
            emptyClassName='text-muted-foreground py-8'
            emptyContent={t('No rules yet')}
            columns={[
              {
                id: 'name',
                header: t('Name'),
                cellClassName: 'font-medium',
                cell: (rule) => rule.name || '-',
              },
              {
                id: 'model-regex',
                header: t('Model Regex'),
                cell: (rule) => (
                  <RuleBadgeList items={rule.model_regex || []} />
                ),
              },
              {
                id: 'key-sources',
                header: t('Key Sources'),
                cell: (rule) => (
                  <RuleBadgeList
                    items={(rule.key_sources || []).map(
                      (src) =>
                        `${src.type}:${src.type === 'gjson' ? src.path : src.key}`
                    )}
                  />
                ),
              },
              {
                id: 'session-header',
                header: t('Session Header'),
                cell: (rule) => <RuleSessionHeaderBadge rule={rule} />,
              },
              {
                id: 'ttl',
                header: t('TTL'),
                cell: (rule) => rule.ttl_seconds || '-',
              },
              {
                id: 'retry',
                header: t('Retry'),
                cell: (rule) => (
                  <StatusBadge
                    label={
                      rule.skip_retry_on_failure ? t('No Retry') : t('Retry')
                    }
                    variant={rule.skip_retry_on_failure ? 'danger' : 'neutral'}
                    copyable={false}
                  />
                ),
              },
              {
                id: 'scope',
                header: t('Scope'),
                cell: (rule) => {
                  const scopeItems = [
                    rule.include_using_group && t('Group'),
                    rule.include_model_name && t('Model'),
                    rule.include_rule_name && t('Rule'),
                  ].filter(Boolean) as string[]
                  if (scopeItems.length === 0) return '-'
                  return <RuleBadgeList items={scopeItems} />
                },
              },
              {
                id: 'cache',
                header: t('Cache'),
                cell: (rule) =>
                  rule.include_rule_name && cacheStats?.by_rule_name
                    ? cacheStats.by_rule_name[rule.name] || 0
                    : 'N/A',
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (rule, idx) => (
                  <div className='flex justify-end gap-1'>
                    {rule.include_rule_name && (
                      <Button
                        variant='ghost'
                        size='icon'
                        className='h-7 w-7'
                        onClick={() => setClearRuleName(rule.name)}
                        title={t('Clear cache for this rule')}
                      >
                        <X className='h-3 w-3' />
                      </Button>
                    )}
                    <Button
                      variant='ghost'
                      size='icon'
                      className='h-7 w-7'
                      onClick={() => {
                        setEditingRule(rule)
                        setRuleTemplateKey(null)
                        setRuleEditorOpen(true)
                      }}
                    >
                      <Edit className='h-3 w-3' />
                    </Button>
                    <Button
                      variant='ghost'
                      size='icon'
                      className='h-7 w-7'
                      onClick={() => setDeleteRuleIndex(idx)}
                    >
                      <Trash2 className='h-3 w-3' />
                    </Button>
                  </div>
                ),
              },
            ]}
          />
        ) : (
          <div className='grid gap-1.5'>
            <Label htmlFor='channel-affinity-rules-json'>
              {t('Rules JSON')}
            </Label>
            <JsonCodeEditor
              id='channel-affinity-rules-json'
              value={jsonText}
              onChange={setJsonText}
              heightClassName='h-[300px] min-h-[300px] max-h-[300px]'
            />
          </div>
        )}

        <Collapsible open={advancedOpen} onOpenChange={setAdvancedOpen}>
          <CollapsibleTrigger
            render={<Button variant='ghost' size='sm' className='px-0' />}
          >
            <ChevronDown
              className={`mr-1 h-3.5 w-3.5 transition-transform ${advancedOpen ? 'rotate-180' : ''}`}
            />
            {t('Advanced settings')}
          </CollapsibleTrigger>
          <CollapsibleContent className='space-y-4 pt-2'>
            {/* Basic Settings */}
            <div className='grid grid-cols-1 gap-4 md:grid-cols-2'>
              <div className='grid gap-1.5'>
                <Label>{t('Max Entries')}</Label>
                <Input
                  type='number'
                  min={0}
                  value={maxEntries}
                  onChange={(e) => setMaxEntries(Number(e.target.value))}
                />
              </div>
              <div className='grid gap-1.5'>
                <Label>{t('Default TTL (seconds)')}</Label>
                <Input
                  type='number'
                  min={0}
                  value={defaultTtl}
                  onChange={(e) => setDefaultTtl(Number(e.target.value))}
                />
              </div>
            </div>

            <SettingsSwitchField
              checked={keepOnChannelDisabled}
              onCheckedChange={setKeepOnChannelDisabled}
              label={t('Keep affinity when channel is disabled')}
              description={t(
                'When enabled, keep the affinity entry even if the affinity channel is disabled or no longer usable for the current group/model. Leave it off to delete the entry and select another channel.'
              )}
            />
          </CollapsibleContent>
        </Collapsible>
      </SettingsSection>

      <RuleEditorDialog
        open={ruleEditorOpen}
        onOpenChange={setRuleEditorOpen}
        rule={editingRule}
        onSave={handleRuleSave}
        templateKey={ruleTemplateKey}
      />

      <ChannelAffinityConfirmDialog
        open={clearAllDialogOpen}
        onOpenChange={setClearAllDialogOpen}
        title={t('Confirm clearing all channel affinity cache')}
        desc={t(
          'This will delete all channel affinity cache entries still in memory.'
        )}
        handleConfirm={handleClearAll}
        destructive
      />

      {clearRuleName !== null && (
        <ChannelAffinityConfirmDialog
          open
          onOpenChange={(v) => !v && setClearRuleName(null)}
          title={t('Confirm clearing cache for this rule')}
          desc={`${t('Rule')}: ${clearRuleName}`}
          handleConfirm={handleClearRule}
          destructive
        />
      )}

      {deleteRuleIndex !== null && (
        <ChannelAffinityConfirmDialog
          open
          onOpenChange={(v) => !v && setDeleteRuleIndex(null)}
          title={t('Confirm deleting this rule')}
          desc={`${t('Rule')}: ${rules[deleteRuleIndex]?.name || '-'}`}
          handleConfirm={handleDeleteRule}
          destructive
          isSaving={saving}
        />
      )}

      <ChannelAffinityConfirmDialog
        open={fillTemplateDialogOpen}
        onOpenChange={setFillTemplateDialogOpen}
        title={t('Fill Codex CLI / Claude CLI Templates')}
        desc={t(
          'This will append 2 template rules (Codex CLI and Claude CLI) to the existing rule list.'
        )}
        handleConfirm={appendCliTemplates}
        isSaving={saving}
      />
    </>
  )
}
