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
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import type { UpdateOptionRequest } from '../../types'
import { SystemInfoSection } from '../system-info-section'

const defaults = {
  SystemName: 'New API',
  Logo: '',
  LoginPageBackground: '',
  RegisterPageBackground: '',
  LoginPageFormPosition: 'left' as 'left' | 'right',
  RegisterPageFormPosition: 'left' as 'left' | 'right',
  Footer: '',
  About: '',
  HomePageContent: '',
  ServerAddress: '',
  TaskPublicAddress: '',
  general_setting: { docs_link: '' },
  legal: { user_agreement: '', privacy_policy: '' },
}

let testI18n: i18n

function Fixture(props: { defaults?: typeof defaults }) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  )

  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <SystemInfoSection defaultValues={props.defaults ?? defaults} />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

async function renderSettings(values = defaults) {
  const route = createRootRoute({
    component: () => <Fixture defaults={values} />,
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
  return screen.findByRole('textbox', { name: 'Login Page Background' })
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} }, zh },
    interpolation: { escapeValue: false },
  })
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

describe('Auth page settings', () => {
  it('saves independent backgrounds and form sides for login and registration', async () => {
    const saved: UpdateOptionRequest[] = []
    const put = vi.spyOn(api, 'put').mockImplementation(async (_url, body) => {
      saved.push(body as UpdateOptionRequest)
      return { data: { success: true, message: '' } } as never
    })
    const user = userEvent.setup()
    const loginBackground = await renderSettings({
      ...defaults,
      LoginPageFormPosition: 'right',
    })

    const [loginLeft, registerLeft] = screen.getAllByRole('button', {
      name: 'Left',
    })
    const [loginRight, registerRight] = screen.getAllByRole('button', {
      name: 'Right',
    })
    expect(loginLeft).toHaveAttribute('aria-pressed', 'false')
    expect(loginRight).toHaveAttribute('aria-pressed', 'true')
    expect(registerLeft).toHaveAttribute('aria-pressed', 'true')
    expect(registerRight).toHaveAttribute('aria-pressed', 'false')

    await user.type(loginBackground, 'https://cdn.example.com/login-bg.jpg')
    await user.type(
      screen.getByRole('textbox', { name: 'Register Page Background' }),
      '/auth/register-bg.mp4'
    )
    await user.click(registerRight)
    expect(registerRight).toHaveAttribute('aria-pressed', 'true')
    expect(loginRight).toHaveAttribute('aria-pressed', 'true')

    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(3))
    expect(saved).toEqual(
      expect.arrayContaining([
        {
          key: 'LoginPageBackground',
          value: 'https://cdn.example.com/login-bg.jpg',
        },
        { key: 'RegisterPageBackground', value: '/auth/register-bg.mp4' },
        { key: 'RegisterPageFormPosition', value: 'right' },
      ])
    )
    expect(saved).toHaveLength(3)
  })

  it('rejects an unsafe background URL without saving', async () => {
    const put = vi.spyOn(api, 'put')
    const user = userEvent.setup()
    const loginBackground = await renderSettings()

    await user.type(loginBackground, 'javascript:alert(1)')
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() =>
      expect(loginBackground).toHaveAttribute('aria-invalid', 'true')
    )
    expect(
      screen.getByText('Enter an http(s) URL or a path starting with /')
    ).toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()
  })
})
