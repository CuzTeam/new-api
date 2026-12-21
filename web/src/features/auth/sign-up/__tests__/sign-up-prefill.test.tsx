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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { Toaster } from '@/components/ui/sonner'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import type { SystemStatus } from '../../types'
import { SignUp } from '../index'

const status: SystemStatus = {
  email_verification: true,
}

async function renderSignUp(path = '/sign-up', initialStatus = status) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, initialStatus)
  const router = createRouter({
    routeTree: createRootRoute({ component: SignUp }),
    history: createMemoryHistory({ initialEntries: [path] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>
  )
  await screen.findByRole('heading', { level: 1 })
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('sign-up activation link prefill', () => {
  it('prefills the email and verification code from an activation link', async () => {
    const post = vi.spyOn(api, 'post')

    await renderSignUp('/sign-up?email=user%2Btag%40example.org&code=001234')

    expect(screen.getByRole('textbox', { name: /email/i })).toHaveValue(
      'user+tag@example.org'
    )
    expect(screen.getByPlaceholderText('Verification code')).toHaveValue(
      '001234'
    )
    expect(screen.getByRole('button', { name: 'Send code' })).toBeEnabled()
    expect(post).not.toHaveBeenCalled()
  })

  it('keeps form validation and does not submit automatically when prefilled', async () => {
    const post = vi.spyOn(api, 'post')
    const user = userEvent.setup()

    await renderSignUp('/sign-up?email=user%40example.org&code=654321')
    await user.click(screen.getByRole('button', { name: 'Continue' }))

    const username = await screen.findByRole('textbox', { name: 'Username' })
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '67'
    )
    await user.click(screen.getByRole('button', { name: 'Continue' }))

    await waitFor(() =>
      expect(username).toHaveAttribute('aria-invalid', 'true')
    )
    expect(post).not.toHaveBeenCalled()

    await user.click(screen.getByRole('button', { name: 'Back' }))
    expect(screen.getByRole('textbox', { name: /email/i })).toHaveValue(
      'user@example.org'
    )
    expect(screen.getByPlaceholderText('Verification code')).toHaveValue(
      '654321'
    )
  })

  it('leaves the fields empty when no prefill parameters are present', async () => {
    await renderSignUp()

    expect(screen.getByRole('textbox', { name: /email/i })).toHaveValue('')
    expect(screen.getByPlaceholderText('Verification code')).toHaveValue('')
    expect(screen.getByRole('button', { name: 'Send code' })).toBeDisabled()
  })
})
