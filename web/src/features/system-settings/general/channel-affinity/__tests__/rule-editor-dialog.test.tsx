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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { RuleEditorDialog } from '../rule-editor-dialog'

async function fillRequiredRuleFields(
  user: ReturnType<typeof userEvent.setup>
) {
  await user.type(
    screen.getByPlaceholderText('prefer-by-conversation-id'),
    'harness'
  )
  await user.type(screen.getByPlaceholderText(/gpt-4o/), '^deepseek-.*$')
  await user.type(
    screen.getByPlaceholderText('metadata.conversation_id'),
    'messages.1.content'
  )
}

describe('RuleEditorDialog session header isolation', () => {
  it('saves the recommended session isolation defaults when enabled', async () => {
    const user = userEvent.setup()
    const onSave = vi.fn()
    render(
      <RuleEditorDialog
        open
        onOpenChange={() => undefined}
        rule={null}
        onSave={onSave}
      />
    )

    await fillRequiredRuleFields(user)

    const switches = screen.getAllByRole('switch')
    await user.click(switches[1])
    expect(await screen.findByDisplayValue('x-opencode-session')).toBeTruthy()

    await user.click(screen.getByRole('button', { name: 'Save' }))

    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'harness',
        model_regex: ['^deepseek-.*$'],
        session_header: 'x-opencode-session',
        session_value_mode: 'affinity_key_hmac',
        session_fallback_mode: 'request_uuid',
        session_tenant_scope: true,
        preserve_client_header: false,
      })
    )
  })

  it('keeps the dialog open when immediate persistence fails', async () => {
    const user = userEvent.setup()
    const onOpenChange = vi.fn()
    let resolveSave: (value: boolean) => void = () => undefined
    const onSave = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveSave = resolve
        })
    )
    render(
      <RuleEditorDialog
        open
        onOpenChange={onOpenChange}
        rule={null}
        onSave={onSave}
      />
    )

    await fillRequiredRuleFields(user)
    await user.click(screen.getByRole('button', { name: 'Save' }))

    expect(
      await screen.findByRole('button', { name: 'Saving...' })
    ).toBeTruthy()
    resolveSave(false)

    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1))
    expect(onOpenChange).not.toHaveBeenCalled()
  })
})
