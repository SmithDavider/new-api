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
import { describe, expect, it } from 'vitest'

import {
  isProtectedBodyOverrideField,
  parseHeaderOverride,
  serializeHeaderOverride,
  validateBodyOverrideJSON,
  validateHeaderOverrideRows,
} from '../request-override'

describe('request override helpers', () => {
  it('parses normal headers while preserving passthrough rules', () => {
    const parsed = parseHeaderOverride(
      JSON.stringify({
        'X-Trace': 'trace-id',
        Authorization: 'Bearer {api_key}',
        '*': true,
        're:^X-Debug-': true,
      })
    )

    expect(parsed.errors).toEqual([])
    expect(parsed.rows).toHaveLength(2)
    expect(parsed.passthroughRules).toEqual({
      '*': true,
      're:^X-Debug-': true,
    })
  })

  it('round trips editable header rows', () => {
    const value = serializeHeaderOverride(
      [
        { id: 'a', name: 'X-Trace', value: 'trace-id' },
        { id: 'b', name: 'Authorization', value: 'Bearer {api_key}' },
      ],
      { '*': true }
    )

    expect(JSON.parse(value)).toEqual({
      '*': true,
      'X-Trace': 'trace-id',
      Authorization: 'Bearer {api_key}',
    })
  })

  it('validates protected, invalid, duplicate and CRLF headers', () => {
    const errors = validateHeaderOverrideRows([
      { id: 'a', name: 'Connection', value: 'close' },
      { id: 'b', name: 'Bad Header', value: 'value' },
      { id: 'c', name: 'X-Test', value: 'one\r\ntwo' },
      { id: 'd', name: 'X-Test', value: 'duplicate' },
    ])

    expect(errors).toEqual(
      expect.arrayContaining([
        'Header is protected: Connection',
        'Invalid header name: Bad Header',
        'Header contains a line break: X-Test',
        'Duplicate header name: X-Test',
      ])
    )
  })

  it('rejects protected body fields and non-object JSON', () => {
    expect(validateBodyOverrideJSON('{"stream":true}')).toEqual([
      'Body field is protected: stream',
    ])
    expect(validateBodyOverrideJSON('[]')).toEqual([
      'Body override must be a JSON object',
    ])
    expect(validateBodyOverrideJSON('{"temperature":0.2}')).toEqual([])
  })

  it('identifies protected top-level operation paths only', () => {
    expect(isProtectedBodyOverrideField('$.stream')).toBe(true)
    expect(isProtectedBodyOverrideField('model')).toBe(true)
    expect(isProtectedBodyOverrideField('messages.0.model')).toBe(false)
  })
})
