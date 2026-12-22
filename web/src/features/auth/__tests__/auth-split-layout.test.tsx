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
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, test } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { AuthSplitLayout } from '../components/auth-split-layout'
import type { AuthMode } from '../components/auth-switch-heading'
import type { SystemStatus } from '../types'

function renderSplitLayout(
  progress?: number,
  mode?: AuthMode,
  status: SystemStatus = { register_enabled: true }
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, status)
  const rootRoute = createRootRoute({
    component: () => (
      <QueryClientProvider client={client}>
        <AuthSplitLayout progress={progress} mode={mode}>
          <div>form content</div>
        </AuthSplitLayout>
      </QueryClientProvider>
    ),
  })
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  return { ...render(<RouterProvider router={router} />), client }
}

describe('AuthSplitLayout', () => {
  test('renders the brand, the form slot and the dark two-column shell', async () => {
    renderSplitLayout(0.5)

    expect(await screen.findByText('form content')).toBeVisible()
    const shell = document.querySelector('[data-slot="auth-split-layout"]')
    expect(shell).toHaveClass('dark')
    expect(screen.getByRole('link', { name: 'New API' })).toBeVisible()
  })

  test('exposes progress through an accessible progressbar', async () => {
    renderSplitLayout(0.67)

    const progressbar = await screen.findByRole('progressbar', {
      name: 'Registration progress',
    })
    expect(progressbar).toHaveAttribute('aria-valuenow', '67')
    expect(progressbar).toHaveAttribute('aria-valuemin', '0')
    expect(progressbar).toHaveAttribute('aria-valuemax', '100')
  })

  test('omits the progressbar when progress is not part of the layout', async () => {
    renderSplitLayout()

    await screen.findByText('form content')
    expect(screen.queryByRole('progressbar')).toBeNull()
  })

  test('renders the cover clip as a muted looped video over a poster', async () => {
    renderSplitLayout(0.5)

    await screen.findByText('form content')
    const video = document.querySelector('video')
    expect(video).not.toBeNull()
    expect(video).toHaveAttribute('src', '/auth/guided-registration.mp4')
    expect(video).toHaveAttribute(
      'poster',
      '/auth/guided-registration-poster.jpg'
    )
    expect(video?.muted).toBe(true)
    expect(video?.loop).toBe(true)
    expect(video?.playsInline).toBe(true)

    const cover = document.querySelector(
      '[data-slot="auth-split-media-column"]'
    )
    expect(cover).toHaveClass('hidden', 'lg:block')
    expect(
      screen.getByRole('button', { name: /background video/ })
    ).toBeVisible()
  })

  test('renders the shared switch with Sign in active on the sign-in page', async () => {
    renderSplitLayout(undefined, 'sign-in')

    const heading = await screen.findByRole('heading', { level: 1 })
    expect(heading).toBeVisible()
    expect(heading).toHaveTextContent('Sign in')
    expect(heading).toHaveTextContent('Sign up')
    expect(
      within(heading).getByRole('link', { name: 'Sign up' })
    ).toHaveAttribute('href', '/sign-up')
    expect(within(heading).queryByRole('link', { name: 'Sign in' })).toBeNull()
    expect(document.querySelector('video')).not.toBeNull()
  })

  test('renders the shared switch with Sign up active on the sign-up page', async () => {
    renderSplitLayout(undefined, 'sign-up')

    const heading = await screen.findByRole('heading', { level: 1 })
    expect(heading).toBeVisible()
    expect(heading).toHaveTextContent('Sign in')
    expect(heading).toHaveTextContent('Sign up')
    expect(
      within(heading).getByRole('link', { name: 'Sign in' })
    ).toHaveAttribute('href', '/sign-in')
    expect(within(heading).queryByRole('link', { name: 'Sign up' })).toBeNull()
  })

  test('hides the Sign up switch on sign-in while registration is closed', async () => {
    renderSplitLayout(undefined, 'sign-in', { register_enabled: false })

    const heading = await screen.findByRole('heading', { level: 1 })
    expect(heading).toHaveTextContent('Sign in')
    expect(within(heading).queryByRole('link', { name: 'Sign up' })).toBeNull()
  })

  test('uses the login page background and form side independently of registration', async () => {
    renderSplitLayout(undefined, 'sign-in', {
      register_enabled: true,
      login_page_background: 'https://cdn.example.com/login-bg.jpg',
      login_page_form_position: 'right',
      register_page_background: 'https://cdn.example.com/register-bg.jpg',
      register_page_form_position: 'left',
    })

    await screen.findByRole('heading', { level: 1 })
    const image = document.querySelector(
      'img[src="https://cdn.example.com/login-bg.jpg"]'
    )
    expect(image).not.toBeNull()
    expect(document.querySelector('video')).toBeNull()
    expect(
      screen.queryByRole('button', { name: /background video/ })
    ).toBeNull()
    expect(
      document.querySelector('[data-slot="auth-split-form-column"]')
    ).toHaveClass('lg:order-2')
    expect(
      document.querySelector('[data-slot="auth-split-media-column"]')
    ).toHaveClass('lg:order-1')
  })

  test('uses the registration page background and form side independently of login', async () => {
    renderSplitLayout(undefined, 'sign-up', {
      register_enabled: true,
      login_page_background: 'https://cdn.example.com/login-bg.jpg',
      login_page_form_position: 'right',
      register_page_background: 'https://cdn.example.com/register-bg.mp4',
      register_page_form_position: 'left',
    })

    await screen.findByRole('heading', { level: 1 })
    const video = document.querySelector('video')
    expect(video).toHaveAttribute(
      'src',
      'https://cdn.example.com/register-bg.mp4'
    )
    expect(video).not.toHaveAttribute('poster')
    expect(
      document.querySelector('[data-slot="auth-split-form-column"]')
    ).toHaveClass('lg:order-1')
    expect(
      document.querySelector('[data-slot="auth-split-media-column"]')
    ).toHaveClass('lg:order-2')
  })

  test('updates the accessible background video control label with playback state', async () => {
    renderSplitLayout(undefined, 'sign-up')

    await screen.findByRole('heading', { level: 1 })
    const video = document.querySelector('video')
    expect(video).not.toBeNull()
    const control = screen.getByRole('button', {
      name: 'Play background video',
    })

    fireEvent.play(video as HTMLVideoElement)
    expect(
      await screen.findByRole('button', { name: 'Pause background video' })
    ).toBe(control)

    fireEvent.pause(video as HTMLVideoElement)
    expect(
      await screen.findByRole('button', { name: 'Play background video' })
    ).toBe(control)
  })

  test('resets the playback control when the background video URL changes', async () => {
    const { client } = renderSplitLayout(undefined, 'sign-up', {
      register_enabled: true,
      register_page_background: 'https://cdn.example.com/first.mp4',
    })

    await screen.findByRole('heading', { level: 1 })
    const firstVideo = document.querySelector('video')
    expect(firstVideo).not.toBeNull()
    fireEvent.play(firstVideo as HTMLVideoElement)
    expect(
      await screen.findByRole('button', { name: 'Pause background video' })
    ).toBeVisible()

    act(() => {
      client.setQueryData(STATUS_QUERY_KEY, {
        register_enabled: true,
        register_page_background: 'https://cdn.example.com/second.mp4',
      })
    })

    expect(
      await screen.findByRole('button', { name: 'Play background video' })
    ).toBeVisible()
    expect(document.querySelector('video')).toHaveAttribute(
      'src',
      'https://cdn.example.com/second.mp4'
    )
  })

  test('falls back to the built-in background when the configured URL is invalid', async () => {
    renderSplitLayout(undefined, 'sign-in', {
      register_enabled: true,
      login_page_background: 'javascript:alert(1)',
    })

    await screen.findByRole('heading', { level: 1 })
    const video = document.querySelector('video')
    expect(video).toHaveAttribute('src', '/auth/guided-registration.mp4')
    expect(video).toHaveAttribute(
      'poster',
      '/auth/guided-registration-poster.jpg'
    )
  })
})
