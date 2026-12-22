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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { Toaster } from '@/components/ui/sonner'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import type { SystemStatus } from '../../types'
import { SignUp } from '../index'

async function renderGuidedSignUp(initialStatus: SystemStatus) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, initialStatus)
  const router = createRouter({
    routeTree: createRootRoute({ component: SignUp }),
    history: createMemoryHistory({ initialEntries: ['/sign-up'] }),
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

describe('guided sign-up', () => {
  it('uses the shared top switch and has no separate bottom sign-in prompt', async () => {
    await renderGuidedSignUp({ email_verification: true })

    const heading = screen.getByRole('heading', { level: 1 })
    expect(heading).toHaveTextContent('Sign in')
    expect(heading).toHaveTextContent('Sign up')
    expect(
      within(heading).getByRole('link', { name: 'Sign in' })
    ).toHaveAttribute('href', '/sign-in')
    expect(within(heading).queryByRole('link', { name: 'Sign up' })).toBeNull()
    expect(screen.getAllByRole('link', { name: 'Sign in' })).toHaveLength(1)
    expect(screen.queryByText('Already have an account?')).toBeNull()
  })

  it('moves through email, account and review steps and submits all values', async () => {
    const user = userEvent.setup()
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: false, message: 'Registration failed' },
    })
    await renderGuidedSignUp({ email_verification: true })

    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '33'
    )

    await user.type(
      screen.getByRole('textbox', { name: 'Email' }),
      'user@example.org'
    )
    await user.type(screen.getByPlaceholderText('Verification code'), '123456')
    await user.click(screen.getByRole('button', { name: 'Continue' }))

    expect(
      await screen.findByRole('textbox', { name: 'Username' })
    ).toBeVisible()
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '67'
    )

    await user.type(screen.getByRole('textbox', { name: 'Username' }), 'alex')
    await user.type(
      screen.getByPlaceholderText('Enter password (8–128 characters)'),
      'StrongPass123!'
    )
    await user.type(
      screen.getByPlaceholderText('Confirm password'),
      'StrongPass123!'
    )
    await user.click(screen.getByRole('button', { name: 'Continue' }))

    expect(
      await screen.findByRole('button', { name: 'Create account' })
    ).toBeEnabled()
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '100'
    )
    expect(screen.getByText('user@example.org')).toBeVisible()
    expect(screen.getByText('alex')).toBeVisible()
    expect(
      screen.queryByPlaceholderText('Enter password (8–128 characters)')
    ).toBeNull()

    await user.click(screen.getByRole('button', { name: 'Create account' }))

    await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    expect(post).toHaveBeenCalledWith(
      '/api/user/register',
      expect.objectContaining({
        username: 'alex',
        password: 'StrongPass123!',
        email: 'user@example.org',
        verification_code: '123456',
      }),
      expect.objectContaining({ params: { turnstile: '' } })
    )
    expect(screen.getByRole('button', { name: 'Create account' })).toBeEnabled()
  })

  it('keeps the verify step when the email is invalid', async () => {
    const user = userEvent.setup()
    await renderGuidedSignUp({ email_verification: true })

    await user.type(
      screen.getByRole('textbox', { name: 'Email' }),
      'not-an-email'
    )
    await user.type(screen.getByPlaceholderText('Verification code'), '123456')
    await user.click(screen.getByRole('button', { name: 'Continue' }))

    expect(
      await screen.findByText('Please enter a valid email address')
    ).toBeVisible()
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '33'
    )
    expect(screen.getByRole('textbox', { name: 'Email' })).toHaveValue(
      'not-an-email'
    )
  })

  it('gates Continue and third-party options behind legal consent on the first step', async () => {
    const user = userEvent.setup()
    await renderGuidedSignUp({
      email_verification: true,
      user_agreement_enabled: true,
      github_oauth: true,
      oauth_register_enabled: true,
    })

    const continueButton = screen.getByRole('button', { name: 'Continue' })
    const githubButton = screen.getByRole('button', {
      name: /Continue with GitHub/,
    })
    expect(continueButton).toBeDisabled()
    expect(githubButton).toBeDisabled()

    await user.click(
      screen.getByRole('checkbox', { name: /I have read and agree to the/ })
    )

    await waitFor(() => expect(continueButton).toBeEnabled())
    expect(githubButton).toBeEnabled()
  })

  it('drops the verify step when email verification is disabled', async () => {
    await renderGuidedSignUp({ email_verification: false })

    expect(screen.queryByRole('textbox', { name: 'Email' })).toBeNull()
    expect(screen.getByRole('textbox', { name: 'Username' })).toBeVisible()
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '50'
    )
  })

  it('returns to the account step from review with values preserved', async () => {
    const user = userEvent.setup()
    await renderGuidedSignUp({ email_verification: true })

    await user.type(
      screen.getByRole('textbox', { name: 'Email' }),
      'user@example.org'
    )
    await user.type(screen.getByPlaceholderText('Verification code'), '123456')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await user.type(
      await screen.findByRole('textbox', { name: 'Username' }),
      'alex'
    )
    await user.type(
      screen.getByPlaceholderText('Enter password (8–128 characters)'),
      'StrongPass123!'
    )
    await user.type(
      screen.getByPlaceholderText('Confirm password'),
      'StrongPass123!'
    )
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await screen.findByRole('button', { name: 'Create account' })

    await user.click(screen.getByRole('button', { name: 'Back' }))

    expect(
      await screen.findByRole('textbox', { name: 'Username' })
    ).toHaveValue('alex')
    expect(
      screen.getByPlaceholderText('Enter password (8–128 characters)')
    ).toHaveValue('StrongPass123!')
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '67'
    )
  })
})
