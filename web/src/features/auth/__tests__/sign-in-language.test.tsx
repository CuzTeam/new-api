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
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, expect, test } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { SignIn } from '../sign-in'

let testI18n: ReturnType<typeof createInstance>

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: 'en',
    supportedLngs: ['en', 'zhCN'],
    resources: {
      en: {
        translation: {
          'Sign in': 'Sign in',
          'Sign up': 'Sign up',
          'Change language': 'Change language',
        },
      },
      zhCN: {
        translation: {
          'Sign in': '登录',
          'Sign up': '注册',
          'Change language': '更改语言',
        },
      },
    },
    interpolation: { escapeValue: false },
  })
})

test('changes the interface language from the sign-in screen', async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    register_enabled: true,
    password_login_enabled: true,
  })
  const root = createRootRoute({ component: Outlet })
  const auth = createRoute({ getParentRoute: () => root, id: '/(auth)' })
  const signInRoute = createRoute({
    getParentRoute: () => auth,
    path: '/sign-in',
    component: SignIn,
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const signUpRoute = createRoute({
    getParentRoute: () => auth,
    path: '/sign-up',
    component: () => <div>Sign up page</div>,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([signInRoute, signUpRoute])]),
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
  await router.load()

  const user = userEvent.setup()
  render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </I18nextProvider>
  )

  const heading = await screen.findByRole('heading', { level: 1 })
  expect(heading).toHaveTextContent('Sign in')
  expect(heading).toHaveTextContent('Sign up')

  await user.click(screen.getByRole('button', { name: 'Change language' }))
  await user.click(await screen.findByRole('menuitem', { name: '简体中文' }))

  await waitFor(() =>
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('登录')
  )
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('注册')
  expect(testI18n.language).toBe('zhCN')
})
