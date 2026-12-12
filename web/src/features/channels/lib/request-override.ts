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
export interface HeaderOverrideRow {
  id: string
  name: string
  value: string
}

export interface ParsedHeaderOverride {
  rows: HeaderOverrideRow[]
  passthroughRules: Record<string, unknown>
  errors: string[]
}

const HTTP_HEADER_TOKEN = new RegExp(
  "^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$"
)

const PROTECTED_HEADER_NAMES = new Set([
  'connection',
  'keep-alive',
  'proxy-authenticate',
  'proxy-authorization',
  'te',
  'trailer',
  'transfer-encoding',
  'upgrade',
  'content-length',
])

const PROTECTED_BODY_FIELDS = new Set(['stream', 'model'])

export function isHeaderPassthroughRuleKey(name: string): boolean {
  const normalized = name.trim().toLowerCase()
  return (
    normalized === '*' ||
    normalized.startsWith('re:') ||
    normalized.startsWith('regex:')
  )
}

export function parseHeaderOverride(value: string): ParsedHeaderOverride {
  const result: ParsedHeaderOverride = {
    rows: [],
    passthroughRules: {},
    errors: [],
  }
  if (!value.trim()) return result

  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch (error) {
    result.errors.push(
      error instanceof Error ? error.message : 'Invalid JSON object'
    )
    return result
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    result.errors.push('Header override must be a JSON object')
    return result
  }

  Object.entries(parsed as Record<string, unknown>).forEach(
    ([name, rawValue], index) => {
      if (isHeaderPassthroughRuleKey(name)) {
        result.passthroughRules[name] = rawValue
        return
      }
      if (typeof rawValue !== 'string') {
        result.errors.push(`Header ${name} must have a string value`)
        return
      }
      result.rows.push({
        id: `header-${index}-${name}`,
        name,
        value: rawValue,
      })
    }
  )
  return result
}

export function serializeHeaderOverride(
  rows: HeaderOverrideRow[],
  passthroughRules: Record<string, unknown> = {}
): string {
  const output: Record<string, unknown> = { ...passthroughRules }
  for (const row of rows) {
    const name = row.name.trim()
    if (!name) continue
    output[name] = row.value
  }
  return Object.keys(output).length > 0 ? JSON.stringify(output, null, 2) : ''
}

export function validateHeaderOverrideRows(rows: HeaderOverrideRow[]): string[] {
  const errors: string[] = []
  const seen = new Set<string>()
  for (const row of rows) {
    const name = row.name.trim()
    if (!name) {
      errors.push('Header name cannot be empty')
      continue
    }
    if (!HTTP_HEADER_TOKEN.test(name)) {
      errors.push(`Invalid header name: ${name}`)
      continue
    }
    const normalized = name.toLowerCase()
    if (PROTECTED_HEADER_NAMES.has(normalized)) {
      errors.push(`Header is protected: ${name}`)
    }
    if (seen.has(normalized)) {
      errors.push(`Duplicate header name: ${name}`)
    }
    seen.add(normalized)
    if (/[\r\n]/.test(row.value)) {
      errors.push(`Header contains a line break: ${name}`)
    }
  }
  return errors
}

export function validateBodyOverrideJSON(value: string): string[] {
  if (!value.trim()) return []
  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch (error) {
    return [error instanceof Error ? error.message : 'Invalid JSON object']
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return ['Body override must be a JSON object']
  }

  const errors: string[] = []
  for (const key of Object.keys(parsed as Record<string, unknown>)) {
    if (PROTECTED_BODY_FIELDS.has(key.toLowerCase())) {
      errors.push(`Body field is protected: ${key}`)
    }
  }
  return errors
}

export function isProtectedBodyOverrideField(path: string): boolean {
  const normalized = path.trim().replace(/^\$?\.?/, '')
  const root = normalized.split(/[.[]/, 1)[0]?.toLowerCase() || ''
  return PROTECTED_BODY_FIELDS.has(root)
}
