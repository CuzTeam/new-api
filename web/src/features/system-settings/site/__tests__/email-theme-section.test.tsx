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
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api, type ApiRequestConfig } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { EmailThemeSection } from '../email-theme-section'

type PreviewResult = {
  format: 'html' | 'text'
  content: string
}

function mockPreviewApi(
  preview: (theme: string, kind: string, lang: string) => PreviewResult | Error
) {
  return vi
    .spyOn(api, 'get')
    .mockImplementation(async (url, config?: ApiRequestConfig) => {
      const theme = String(config?.params?.theme ?? '')
      const kind = String(config?.params?.kind ?? '')
      const lang = String(config?.params?.lang ?? '')
      if (url === '/api/option/email_theme_customization') {
        return {
          data: {
            success: true,
            message: '',
            data: {
              theme,
              kind,
              lang,
              images: [],
              texts: [],
            },
          },
        }
      }
      if (url !== '/api/option/email_theme_preview') {
        throw new Error(`Unexpected GET ${url}`)
      }
      const result = preview(theme, kind, lang)
      if (result instanceof Error) throw result
      return {
        data: {
          success: true,
          message: '',
          data: {
            theme,
            format: result.format,
            content: result.content,
          },
        },
      }
    })
}

async function renderSection(defaultValue = 'plain') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })

  function Layout() {
    const [actionsContainer, setActionsContainer] =
      useState<HTMLDivElement | null>(null)
    const [titleStatusContainer, setTitleStatusContainer] =
      useState<HTMLSpanElement | null>(null)
    return (
      <>
        <div ref={setActionsContainer} />
        <span ref={setTitleStatusContainer} />
        <SettingsPageProvider
          actionsContainer={actionsContainer}
          titleStatusContainer={titleStatusContainer}
        >
          <Outlet />
        </SettingsPageProvider>
      </>
    )
  }

  const rootRoute = createRootRoute({ component: Layout })
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <EmailThemeSection defaultValue={defaultValue} />,
  })
  const otherRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/other',
    component: () => <div>Other page</div>,
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute, otherRoute]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return { router, client }
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('email theme settings', () => {
  it('renders all five themes with Plain selected and a plain text badge', async () => {
    mockPreviewApi(() => ({
      format: 'text',
      content: 'Plain verification email',
    }))

    const { client } = await renderSection()

    expect(screen.getAllByRole('radio')).toHaveLength(5)
    expect(screen.getByRole('radio', { name: /^Plain/ })).toBeChecked()
    expect(screen.getByText('Plain text')).toBeVisible()
    for (const name of ['Barebone', 'Matte', 'Protocol', 'Studio']) {
      expect(screen.getByRole('radio', { name })).not.toBeChecked()
    }
    expect(screen.getAllByRole('tab')).toHaveLength(5)
    expect(screen.getByRole('tab', { name: 'Password reset' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(
      screen.getByText('Sample email for the selected template')
    ).toBeVisible()
    expect(
      screen.getByText(
        'Email footers use the existing Footer setting under Site & Branding → System Information.'
      )
    ).toBeVisible()
    expect(await screen.findByText('Plain verification email')).toBeVisible()
    expect(
      client.getQueryCache().find({
        queryKey: ['email-theme-preview', 'plain', 'password_reset', 'en'],
      })
    ).toBeDefined()
  })

  it('switches the live preview between text and HTML when the theme changes', async () => {
    const get = mockPreviewApi((theme) =>
      theme === 'barebone'
        ? {
            format: 'html',
            content: '<html><body><p>Barebone verification</p></body></html>',
          }
        : { format: 'text', content: 'Plain verification email' }
    )
    const user = userEvent.setup()

    await renderSection()

    expect(await screen.findByText('Plain verification email')).toBeVisible()
    expect(screen.queryByTitle('Email preview')).not.toBeInTheDocument()
    expect(get).toHaveBeenCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'plain', kind: 'password_reset', lang: 'en' },
    })

    await user.click(screen.getByRole('radio', { name: 'Barebone' }))

    expect(screen.getByRole('radio', { name: 'Barebone' })).toBeChecked()
    expect(await screen.findByTitle('Email preview')).toHaveAttribute(
      'srcdoc',
      '<html><body><p>Barebone verification</p></body></html>'
    )
    expect(get).toHaveBeenCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'barebone', kind: 'password_reset', lang: 'en' },
    })
  })

  it('fetches the preview for the selected template kind without saving it', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    const get = mockPreviewApi((theme, kind) => ({
      format: 'text',
      content: `${kind} preview for ${theme}`,
    }))
    const user = userEvent.setup()

    await renderSection()

    expect(
      await screen.findByText('password_reset preview for plain')
    ).toBeVisible()
    for (const label of [
      'Welcome',
      'Activation',
      'Password reset',
      'Subscription confirmation',
      'Subscription update',
    ]) {
      expect(screen.getByRole('tab', { name: label })).toBeVisible()
    }
    expect(get).toHaveBeenCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'plain', kind: 'password_reset', lang: 'en' },
    })

    await user.click(screen.getByRole('tab', { name: 'Activation' }))

    expect(
      await screen.findByText('activation preview for plain')
    ).toBeVisible()
    expect(screen.getByRole('tab', { name: 'Activation' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(screen.getByRole('tab', { name: 'Password reset' })).toHaveAttribute(
      'aria-selected',
      'false'
    )
    expect(get).toHaveBeenCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'plain', kind: 'activation', lang: 'en' },
    })
    expect(screen.queryByText('Unsaved changes')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Reset' })).toBeDisabled()

    await user.click(screen.getByRole('radio', { name: 'Matte' }))
    expect(
      await screen.findByText('activation preview for matte')
    ).toBeVisible()
    expect(get).toHaveBeenLastCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'matte', kind: 'activation', lang: 'en' },
    })
    expect(put).not.toHaveBeenCalled()
  })

  it('saves only the changed EmailTheme and disables reset after saving', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    mockPreviewApi(() => ({ format: 'text', content: 'Preview text' }))
    const user = userEvent.setup()

    await renderSection()

    await user.click(screen.getByRole('radio', { name: 'Matte' }))

    expect(screen.getByText('Unsaved changes')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Reset' })).toBeEnabled()
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'EmailTheme',
        value: 'matte',
      })
    )
    expect(put).toHaveBeenCalledTimes(1)
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Reset' })).toBeDisabled()
    )
    expect(screen.queryByText('Unsaved changes')).not.toBeInTheDocument()
  })

  it('resets the selection to the saved theme without sending a request', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    mockPreviewApi(() => ({ format: 'text', content: 'Preview text' }))
    const user = userEvent.setup()

    await renderSection()

    await user.click(screen.getByRole('radio', { name: 'Studio' }))
    expect(screen.getByText('Unsaved changes')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Reset' }))

    expect(screen.getByRole('radio', { name: /^Plain/ })).toBeChecked()
    expect(screen.getByRole('radio', { name: 'Studio' })).not.toBeChecked()
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Reset' })).toBeDisabled()
    )
    expect(screen.queryByText('Unsaved changes')).not.toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()
  })

  it('shows an error with retry and reloads the preview after a failed request', async () => {
    let attempts = 0
    mockPreviewApi(() => {
      attempts += 1
      if (attempts === 1) {
        return new Error('Preview unavailable')
      }
      return { format: 'html', content: '<p>Recovered preview</p>' }
    })
    const user = userEvent.setup()

    await renderSection()

    expect(
      await screen.findByText('Failed to load email preview')
    ).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByTitle('Email preview')).toHaveAttribute(
      'srcdoc',
      '<p>Recovered preview</p>'
    )
    expect(attempts).toBe(2)
  })

  it('falls back to Plain when the stored value is not a supported theme', async () => {
    const get = mockPreviewApi(() => ({
      format: 'text',
      content: 'Plain verification email',
    }))

    await renderSection('mystery')

    expect(screen.getByRole('radio', { name: /^Plain/ })).toBeChecked()
    expect(await screen.findByText('Plain verification email')).toBeVisible()
    expect(get).toHaveBeenCalledWith('/api/option/email_theme_preview', {
      params: { theme: 'plain', kind: 'password_reset', lang: 'en' },
    })
  })
})
