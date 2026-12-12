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
import { Code2, Plus, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { JsonCodeEditor } from '@/components/json-code-editor'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import {
  parseHeaderOverride,
  serializeHeaderOverride,
  validateHeaderOverrideRows,
  type HeaderOverrideRow,
} from '../lib/request-override'

interface Props {
  value: string
  onChange: (value: string) => void
  disabled?: boolean
}

export function RequestHeaderOverrideEditor(props: Props) {
  const { t } = useTranslation()
  const initial = parseHeaderOverride(props.value)
  const [mode, setMode] = useState<'rows' | 'json'>(
    initial.errors.length > 0 ? 'json' : 'rows'
  )
  const [rows, setRows] = useState<HeaderOverrideRow[]>(initial.rows)
  const [passthroughRules, setPassthroughRules] = useState<
    Record<string, unknown>
  >(initial.passthroughRules)
  const lastEmittedValue = useRef(props.value)

  useEffect(() => {
    if (props.value === lastEmittedValue.current) return
    const parsed = parseHeaderOverride(props.value)
    lastEmittedValue.current = props.value
    setRows(parsed.rows)
    setPassthroughRules(parsed.passthroughRules)
    if (parsed.errors.length > 0) setMode('json')
  }, [props.value])

  const commit = (
    nextRows: HeaderOverrideRow[],
    nextPassthrough = passthroughRules
  ) => {
    setRows(nextRows)
    setPassthroughRules(nextPassthrough)
    const nextValue = serializeHeaderOverride(nextRows, nextPassthrough)
    lastEmittedValue.current = nextValue
    props.onChange(nextValue)
  }

  const updateRow = (id: string, patch: Partial<HeaderOverrideRow>) => {
    commit(rows.map((row) => (row.id === id ? { ...row, ...patch } : row)))
  }

  const addRow = (name = '', value = '') => {
    commit([
      ...rows,
      {
        id: `header-${Date.now()}-${rows.length}`,
        name,
        value,
      },
    ])
  }

  const removeRow = (id: string) => {
    commit(rows.filter((row) => row.id !== id))
  }

  const addApiKeyTemplate = () => {
    if (rows.some((row) => row.name.toLowerCase() === 'authorization')) {
      return
    }
    addRow('Authorization', 'Bearer {api_key}')
  }

  const addPassthroughAll = () => {
    if ('*' in passthroughRules) return
    commit(rows, { ...passthroughRules, '*': true })
  }

  const clearAll = () => {
    commit([], {})
  }

  const switchToRows = () => {
    const parsed = parseHeaderOverride(props.value)
    setRows(parsed.rows)
    setPassthroughRules(parsed.passthroughRules)
    setMode(parsed.errors.length > 0 ? 'json' : 'rows')
  }

  const errors = [
    ...parseHeaderOverride(props.value).errors,
    ...validateHeaderOverrideRows(rows),
  ].filter((error, index, all) => all.indexOf(error) === index)

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Label>{t('Header overrides')}</Label>
        <div className='flex flex-wrap gap-2'>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={props.disabled}
            onClick={addApiKeyTemplate}
          >
            {t('API key header')}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={props.disabled}
            onClick={addPassthroughAll}
          >
            {t('Pass through all')}
          </Button>
          <Button
            type='button'
            variant={mode === 'rows' ? 'default' : 'outline'}
            size='sm'
            disabled={props.disabled}
            onClick={switchToRows}
          >
            {t('Rows')}
          </Button>
          <Button
            type='button'
            variant={mode === 'json' ? 'default' : 'outline'}
            size='sm'
            disabled={props.disabled}
            onClick={() => setMode('json')}
          >
            <Code2 className='mr-1 h-3 w-3' />
            JSON
          </Button>
        </div>
      </div>

      {mode === 'rows' ? (
        <div className='space-y-2'>
          {rows.length === 0 && (
            <p className='text-muted-foreground text-xs'>
              {t('No header overrides configured.')}
            </p>
          )}
          {rows.map((row, index) => (
            <div
              key={row.id}
              className='grid grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)_auto] gap-2'
            >
              <Input
                aria-label={t('Header name')}
                placeholder={t('Header name')}
                value={row.name}
                disabled={props.disabled}
                onChange={(event) =>
                  updateRow(row.id, { name: event.target.value })
                }
              />
              <Input
                aria-label={t('Header value')}
                placeholder={t('Header value')}
                value={row.value}
                disabled={props.disabled}
                onChange={(event) =>
                  updateRow(row.id, { value: event.target.value })
                }
              />
              <Button
                type='button'
                variant='ghost'
                size='icon'
                aria-label={`${t('Delete header')} ${index + 1}`}
                disabled={props.disabled}
                onClick={() => removeRow(row.id)}
              >
                <Trash2 className='h-4 w-4' />
              </Button>
            </div>
          ))}
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={props.disabled}
            onClick={() => addRow()}
          >
            <Plus className='mr-1 h-3 w-3' />
            {t('Add header')}
          </Button>
          {Object.keys(passthroughRules).length > 0 && (
            <p className='text-muted-foreground text-xs'>
              {t('Advanced passthrough rules are preserved in JSON mode.')}
            </p>
          )}
        </div>
      ) : (
        <JsonCodeEditor
          value={props.value}
          onChange={(value) => {
            lastEmittedValue.current = value
            props.onChange(value)
          }}
          disabled={props.disabled}
          placeholder={t('Enter JSON to override request headers')}
          heightClassName='h-40 min-h-40 max-h-40'
        />
      )}

      {errors.length > 0 && (
        <Alert variant='destructive'>
          <AlertDescription>
            <ul className='list-disc pl-4'>
              {errors.map((error) => (
                <li key={error}>{error}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          {t('Supported variables')}:{' '}
          <code className='bg-muted rounded px-1 py-0.5'>{'{api_key}'}</code>,{' '}
          <code className='bg-muted rounded px-1 py-0.5'>
            {'{client_header:NAME}'}
          </code>
        </p>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          disabled={props.disabled}
          onClick={clearAll}
        >
          {t('Clear')}
        </Button>
      </div>
    </div>
  )
}
