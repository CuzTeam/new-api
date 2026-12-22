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
import { describe, expect, it } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import type { SystemStatus } from '../../types'
import { UserAuthForm } from '../components/user-auth-form'

async function renderSignInForm(status: SystemStatus) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, status)
  const router = createRouter({
    routeTree: createRootRoute({ component: () => <UserAuthForm /> }),
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('sign-in form consistency', () => {
  it('places the primary Sign in action before third-party providers and gates both behind legal consent', async () => {
    const user = userEvent.setup()
    await renderSignInForm({
      password_login_enabled: true,
      user_agreement_enabled: true,
      github_oauth: true,
    })

    const signInButton = await screen.findByRole('button', { name: 'Sign in' })
    const githubButton = screen.getByRole('button', {
      name: /Continue with GitHub/,
    })
    expect(
      signInButton.compareDocumentPosition(githubButton) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(signInButton).toBeDisabled()
    expect(githubButton).toBeDisabled()

    await user.click(
      screen.getByRole('checkbox', { name: /I have read and agree to the/ })
    )

    await waitFor(() => expect(signInButton).toBeEnabled())
    expect(githubButton).toBeEnabled()
  })
})
