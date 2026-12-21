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
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api, type ApiRequestConfig } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import type { UpdateEmailThemeCustomizationRequest } from '../../types'
import { EmailThemeSection } from '../email-theme-section'

type ApiMockOptions = {
  failCustomization?: () => boolean
  failSave?: (request: UpdateEmailThemeCustomizationRequest) => boolean
}

function createApiMock(options: ApiMockOptions = {}) {
  const imageOverrides = new Map<string, Record<string, string>>()
  const textOverrides = new Map<string, Record<string, string>>()
  const previewRequests: Array<{ theme: string; kind: string; lang: string }> =
    []
  const customizationRequests: Array<{
    theme: string
    kind: string
    lang: string
  }> = []
  const saveRequests: UpdateEmailThemeCustomizationRequest[] = []

  function buildCustomization(theme: string, kind: string, lang: string) {
    const imageKey = `${theme}|${kind}`
    const textKey = `${imageKey}|${lang}`
    const imageBase =
      theme === 'plain'
        ? []
        : [
            {
              key: 'logo',
              label: 'Logo',
              value: 'https://assets.example.com/logo.png',
              default: 'https://assets.example.com/logo.png',
            },
            {
              key: 'cover',
              label: 'Cover image',
              value: 'https://assets.example.com/cover.png',
              default: 'https://assets.example.com/cover.png',
            },
          ]
    const textBase = [
      {
        key: 'email.welcome.subject',
        label: 'Subject',
        value: `${lang} ${kind} subject`,
        default: `${lang} ${kind} subject`,
        multiline: false,
      },
      {
        key: 'email.welcome.intro',
        label: 'Intro',
        value: `${lang} ${kind} intro`,
        default: `${lang} ${kind} intro`,
        multiline: true,
      },
    ]

    return {
      theme,
      kind,
      lang,
      images: imageBase.map((field) => {
        const raw = imageOverrides.get(imageKey)?.[field.key]
        const overridden =
          raw !== undefined && raw !== '' && raw !== field.default
        return {
          ...field,
          value: overridden ? raw : field.value,
          overridden,
        }
      }),
      texts: textBase.map((field) => {
        const value = textOverrides.get(textKey)?.[field.key] ?? field.value
        return { ...field, value, overridden: value !== field.default }
      }),
    }
  }

  const get = vi
    .spyOn(api, 'get')
    .mockImplementation(async (url, config?: ApiRequestConfig) => {
      const theme = String(config?.params?.theme ?? '')
      const kind = String(config?.params?.kind ?? '')
      const lang = String(config?.params?.lang ?? '')
      if (url === '/api/option/email_theme_preview') {
        previewRequests.push({ theme, kind, lang })
        return {
          data: {
            success: true,
            message: '',
            data: {
              theme,
              format: 'html',
              content: `<p>${theme} ${kind} ${lang} preview</p>`,
            },
          },
        }
      }
      if (url === '/api/option/email_theme_customization') {
        customizationRequests.push({ theme, kind, lang })
        if (options.failCustomization?.()) {
          throw new Error('Customization unavailable')
        }
        return {
          data: {
            success: true,
            message: '',
            data: buildCustomization(theme, kind, lang),
          },
        }
      }
      throw new Error(`Unexpected GET ${url}`)
    })

  const put = vi.spyOn(api, 'put').mockImplementation(async (url, body) => {
    if (url !== '/api/option/email_theme_customization') {
      throw new Error(`Unexpected PUT ${url}`)
    }
    const request = body as UpdateEmailThemeCustomizationRequest
    saveRequests.push(request)
    if (options.failSave?.(request)) {
      return {
        data: {
          success: false,
          message: 'Invalid email template text',
          message_key: 'Invalid email template text',
        },
      }
    }
    if (request.images) {
      imageOverrides.set(`${request.theme}|${request.kind}`, {
        ...request.images,
      })
    }
    if (request.texts) {
      textOverrides.set(`${request.theme}|${request.kind}|${request.lang}`, {
        ...request.texts,
      })
    }
    return {
      data: {
        success: true,
        message: '',
        data: buildCustomization(request.theme, request.kind, request.lang),
      },
    }
  })

  return {
    get,
    put,
    previewRequests,
    customizationRequests,
    saveRequests,
  }
}

async function renderSection(
  options: {
    defaultValue?: string
    uiLanguage?: string
  } = {}
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  let testI18n: i18n | null = null
  if (options.uiLanguage) {
    testI18n = createInstance()
    await testI18n.use(initReactI18next).init({
      lng: options.uiLanguage,
      fallbackLng: 'en',
      resources: {
        en: { translation: {} },
        zh: { translation: {} },
        'zh-TW': { translation: {} },
        fr: { translation: {} },
      },
      interpolation: { escapeValue: false },
    })
  }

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

  const defaultValue = options.defaultValue ?? 'barebone'
  const rootRoute = createRootRoute({ component: Layout })
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <EmailThemeSection defaultValue={defaultValue} />,
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  const tree = (
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  render(
    testI18n ? <I18nextProvider i18n={testI18n}>{tree}</I18nextProvider> : tree
  )
  return { router, client }
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('email theme customizer', () => {
  it('renders image and text fields before the preview with a side-by-side desktop layout', async () => {
    const apiMock = createApiMock()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    expect(
      await within(sidebar).findByRole('textbox', { name: 'Subject' })
    ).toHaveValue('en password_reset subject')
    const intro = within(sidebar).getByRole('textbox', { name: 'Intro' })
    expect(intro).toHaveValue('en password_reset intro')
    expect(intro.tagName).toBe('TEXTAREA')
    const logo = within(sidebar).getByRole('textbox', { name: 'Logo' })
    expect(logo).toHaveValue('')
    expect(logo).toHaveAttribute(
      'placeholder',
      'https://assets.example.com/logo.png'
    )
    const cover = within(sidebar).getByRole('textbox', {
      name: 'Cover image',
    })
    expect(cover).toBeVisible()
    expect(cover).toHaveValue('')
    expect(cover).toHaveAttribute(
      'placeholder',
      'https://assets.example.com/cover.png'
    )
    expect(within(sidebar).getByText('Images')).toBeVisible()
    expect(
      within(sidebar).getByText(
        'Placeholders are filled automatically. Keep the braces and variable names intact.'
      )
    ).toBeVisible()
    expect(
      within(sidebar).getByRole('combobox', { name: 'Email language' })
    ).toHaveTextContent('English')
    const saveButton = within(sidebar).getByRole('button', {
      name: 'Save content',
    })
    expect(saveButton).toBeDisabled()
    expect(saveButton.parentElement).toHaveClass(
      'lg:sticky',
      'lg:bottom-0',
      'lg:bg-card'
    )

    const frame = await screen.findByTitle('Email preview')
    expect(
      sidebar.compareDocumentPosition(frame) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(sidebar.parentElement).toHaveClass(
      'grid',
      'lg:grid-cols-[340px_minmax(0,1fr)]'
    )
    expect(sidebar).toHaveClass('lg:max-h-[780px]', 'lg:overflow-y-auto')
    expect(apiMock.previewRequests).toContainEqual({
      theme: 'barebone',
      kind: 'password_reset',
      lang: 'en',
    })
    expect(apiMock.customizationRequests).toContainEqual({
      theme: 'barebone',
      kind: 'password_reset',
      lang: 'en',
    })
  })

  it('saves all current image fields and current-language text fields', async () => {
    const successToast = vi.spyOn(toast, 'success')
    const apiMock = createApiMock()
    const user = userEvent.setup()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    const save = await within(sidebar).findByRole('button', {
      name: 'Save content',
    })
    expect(save).toBeDisabled()

    const logo = within(sidebar).getByRole('textbox', { name: 'Logo' })
    fireEvent.change(logo, {
      target: { value: 'https://cdn.example.com/logo.png' },
    })
    const subject = within(sidebar).getByRole('textbox', { name: 'Subject' })
    fireEvent.change(subject, {
      target: { value: 'Hello {{.SystemName}}' },
    })

    expect(within(sidebar).getByText('Unsaved changes')).toBeVisible()
    expect(save).toBeEnabled()

    const previewCountBefore = apiMock.previewRequests.length
    await user.click(save)

    await waitFor(() => expect(apiMock.put).toHaveBeenCalledTimes(1))
    expect(apiMock.saveRequests[0]).toEqual({
      theme: 'barebone',
      kind: 'password_reset',
      lang: 'en',
      images: {
        logo: 'https://cdn.example.com/logo.png',
        cover: '',
      },
      texts: {
        'email.welcome.subject': 'Hello {{.SystemName}}',
        'email.welcome.intro': 'en password_reset intro',
      },
    })
    await waitFor(() =>
      expect(successToast).toHaveBeenCalledWith('Email template saved')
    )
    await waitFor(() =>
      expect(
        within(sidebar).getByRole('button', { name: 'Save content' })
      ).toBeDisabled()
    )
    expect(
      within(sidebar).queryByText('Unsaved changes')
    ).not.toBeInTheDocument()
    await waitFor(() =>
      expect(apiMock.previewRequests.length).toBeGreaterThan(previewCountBefore)
    )
    const savedLogo = within(sidebar).getByRole('textbox', { name: 'Logo' })
    expect(savedLogo).toHaveValue('https://cdn.example.com/logo.png')
    expect(savedLogo).toHaveAttribute(
      'placeholder',
      'https://assets.example.com/logo.png'
    )
  })

  it('shows image defaults as placeholders and clears an override when the field is emptied', async () => {
    const apiMock = createApiMock()
    const user = userEvent.setup()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    const logo = await within(sidebar).findByRole('textbox', { name: 'Logo' })
    expect(logo).toHaveValue('')
    expect(logo).toHaveAttribute(
      'placeholder',
      'https://assets.example.com/logo.png'
    )

    await user.type(logo, 'https://cdn.example.com/custom-logo.png')
    await user.click(
      within(sidebar).getByRole('button', { name: 'Save content' })
    )
    await waitFor(() => expect(apiMock.put).toHaveBeenCalledTimes(1))
    expect(apiMock.saveRequests[0].images?.logo).toBe(
      'https://cdn.example.com/custom-logo.png'
    )
    await waitFor(() =>
      expect(
        within(sidebar).getByRole('textbox', { name: 'Logo' })
      ).toHaveValue('https://cdn.example.com/custom-logo.png')
    )

    const savedLogo = within(sidebar).getByRole('textbox', { name: 'Logo' })
    await user.clear(savedLogo)
    await user.click(
      within(sidebar).getByRole('button', { name: 'Save content' })
    )
    await waitFor(() => expect(apiMock.put).toHaveBeenCalledTimes(2))
    expect(apiMock.saveRequests[1].images?.logo).toBe('')
    await waitFor(() =>
      expect(
        within(sidebar).getByRole('textbox', { name: 'Logo' })
      ).toHaveValue('')
    )
    expect(
      within(sidebar).getByRole('textbox', { name: 'Logo' })
    ).toHaveAttribute('placeholder', 'https://assets.example.com/logo.png')
  })

  it('preserves drafts when switching template and language and shares images across languages', async () => {
    const apiMock = createApiMock()
    const user = userEvent.setup()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    const subject = await within(sidebar).findByRole('textbox', {
      name: 'Subject',
    })
    await user.clear(subject)
    await user.type(subject, 'Draft EN subject')
    const logo = within(sidebar).getByRole('textbox', { name: 'Logo' })
    await user.clear(logo)
    await user.type(logo, 'https://cdn.example.com/shared-logo.png')

    await user.click(screen.getByRole('tab', { name: 'Activation' }))
    await waitFor(() =>
      expect(apiMock.customizationRequests).toContainEqual({
        theme: 'barebone',
        kind: 'activation',
        lang: 'en',
      })
    )
    expect(
      await within(sidebar).findByRole('textbox', { name: 'Subject' })
    ).toHaveValue('en activation subject')
    const activationLogo = within(sidebar).getByRole('textbox', {
      name: 'Logo',
    })
    expect(activationLogo).toHaveValue('')
    expect(activationLogo).toHaveAttribute(
      'placeholder',
      'https://assets.example.com/logo.png'
    )
    expect(
      within(sidebar).getByRole('button', { name: 'Save content' })
    ).toBeDisabled()

    await user.click(screen.getByRole('tab', { name: 'Password reset' }))
    expect(
      await within(sidebar).findByRole('textbox', { name: 'Subject' })
    ).toHaveValue('Draft EN subject')
    expect(within(sidebar).getByRole('textbox', { name: 'Logo' })).toHaveValue(
      'https://cdn.example.com/shared-logo.png'
    )
    expect(within(sidebar).getByText('Unsaved changes')).toBeVisible()

    const language = within(sidebar).getByRole('combobox', {
      name: 'Email language',
    })
    await user.click(language)
    await user.click(await screen.findByRole('option', { name: '简体中文' }))
    await waitFor(() =>
      expect(apiMock.customizationRequests).toContainEqual({
        theme: 'barebone',
        kind: 'password_reset',
        lang: 'zh-CN',
      })
    )
    await waitFor(() =>
      expect(apiMock.previewRequests).toContainEqual({
        theme: 'barebone',
        kind: 'password_reset',
        lang: 'zh-CN',
      })
    )
    const zhSubject = await within(sidebar).findByRole('textbox', {
      name: 'Subject',
    })
    await waitFor(() =>
      expect(zhSubject).toHaveValue('zh-CN password_reset subject')
    )
    expect(within(sidebar).getByRole('textbox', { name: 'Logo' })).toHaveValue(
      'https://cdn.example.com/shared-logo.png'
    )
    await user.clear(zhSubject)
    await user.type(zhSubject, '草稿中文')

    await user.click(language)
    await user.click(await screen.findByRole('option', { name: 'English' }))
    await waitFor(() =>
      expect(
        within(sidebar).getByRole('textbox', { name: 'Subject' })
      ).toHaveValue('Draft EN subject')
    )

    await user.click(language)
    await user.click(await screen.findByRole('option', { name: '简体中文' }))
    await waitFor(() =>
      expect(
        within(sidebar).getByRole('textbox', { name: 'Subject' })
      ).toHaveValue('草稿中文')
    )
    expect(apiMock.put).not.toHaveBeenCalled()
  })

  it('shows an error with retry for template content and recovers', async () => {
    let failed = false
    const apiMock = createApiMock({
      failCustomization: () => {
        if (failed) return false
        failed = true
        return true
      },
    })
    const user = userEvent.setup()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    expect(
      await within(sidebar).findByText('Failed to load template content')
    ).toBeVisible()

    await user.click(within(sidebar).getByRole('button', { name: 'Retry' }))

    expect(
      await within(sidebar).findByRole('textbox', { name: 'Subject' })
    ).toHaveValue('en password_reset subject')
    expect(apiMock.customizationRequests.length).toBeGreaterThanOrEqual(2)
  })

  it('surfaces server validation errors and keeps the unsaved draft', async () => {
    const errorToast = vi.spyOn(toast, 'error')
    createApiMock({ failSave: () => true })
    const user = userEvent.setup()

    await renderSection()

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    const subject = await within(sidebar).findByRole('textbox', {
      name: 'Subject',
    })
    fireEvent.change(subject, {
      target: { value: 'Invalid {{.Missing}}' },
    })
    await user.click(
      within(sidebar).getByRole('button', { name: 'Save content' })
    )

    await waitFor(() =>
      expect(errorToast).toHaveBeenCalledWith('Invalid email template text')
    )
    expect(
      within(sidebar).getByRole('textbox', { name: 'Subject' })
    ).toHaveValue('Invalid {{.Missing}}')
    expect(
      within(sidebar).getByRole('button', { name: 'Save content' })
    ).toBeEnabled()
    expect(within(sidebar).getByText('Unsaved changes')).toBeVisible()
  })

  it('hides the images section for the plain theme', async () => {
    createApiMock()

    await renderSection({ defaultValue: 'plain' })

    const sidebar = await screen.findByRole('complementary', {
      name: 'Template content',
    })
    expect(
      await within(sidebar).findByRole('textbox', { name: 'Subject' })
    ).toBeVisible()
    expect(within(sidebar).queryByText('Images')).not.toBeInTheDocument()
  })

  it.each([
    ['zh', 'zh-CN'],
    ['zh-TW', 'zh-TW'],
    ['fr', 'en'],
  ])(
    'defaults the email language from the UI language %s',
    async (uiLanguage, expectedLanguage) => {
      const apiMock = createApiMock()

      await renderSection({ uiLanguage })

      await waitFor(() =>
        expect(apiMock.previewRequests).toContainEqual({
          theme: 'barebone',
          kind: 'password_reset',
          lang: expectedLanguage,
        })
      )
      await waitFor(() =>
        expect(apiMock.customizationRequests).toContainEqual({
          theme: 'barebone',
          kind: 'password_reset',
          lang: expectedLanguage,
        })
      )
    }
  )
})
