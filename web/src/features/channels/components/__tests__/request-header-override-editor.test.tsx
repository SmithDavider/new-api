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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { RequestHeaderOverrideEditor } from '../request-header-override-editor'

describe('RequestHeaderOverrideEditor', () => {
  it('adds a header through the row editor', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<RequestHeaderOverrideEditor value='' onChange={onChange} />)

    await user.click(screen.getByRole('button', { name: /add header/i }))
    await user.type(screen.getByLabelText(/header name/i), 'X-Trace')
    await user.type(screen.getByLabelText(/header value/i), 'trace-id')

    expect(onChange).toHaveBeenLastCalledWith(
      JSON.stringify({ 'X-Trace': 'trace-id' }, null, 2)
    )
  })

  it('shows protected and malformed header errors', () => {
    render(
      <RequestHeaderOverrideEditor
        value={JSON.stringify({ Connection: 'close', 'Bad Header': 'value' })}
        onChange={vi.fn()}
      />
    )

    expect(
      screen.getByText(/header is protected: connection/i)
    ).toBeTruthy()
    expect(
      screen.getByText(/invalid header name: bad header/i)
    ).toBeTruthy()
  })

  it('inserts the api key header preset', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<RequestHeaderOverrideEditor value='' onChange={onChange} />)

    await user.click(screen.getByRole('button', { name: /api key header/i }))

    expect(onChange).toHaveBeenLastCalledWith(
      JSON.stringify({ Authorization: 'Bearer {api_key}' }, null, 2)
    )
  })
})
