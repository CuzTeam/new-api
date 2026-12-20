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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { convertDetectedLanguage } from '@/i18n/languages'
import {
  createServerError,
  requireServerSuccess,
} from '@/lib/server-error-message'

import { getEmailThemePreview } from '../api'
import { SettingsCard } from '../components/settings-card'
import type {
  EmailThemeId,
  EmailThemeLanguage,
  EmailThemePreviewKind,
} from '../types'
import { EmailThemeCustomizer } from './email-theme-customizer'

const EMAIL_THEME_PREVIEW_KINDS = [
  { value: 'welcome', labelKey: 'Welcome' },
  { value: 'activation', labelKey: 'Activation' },
  { value: 'password_reset', labelKey: 'Password reset' },
  { value: 'subscription_confirmation', labelKey: 'Subscription confirmation' },
  { value: 'subscription_update', labelKey: 'Subscription update' },
] as const satisfies ReadonlyArray<{
  value: EmailThemePreviewKind
  labelKey: string
}>

function defaultEmailThemeLanguage(
  language: string | undefined
): EmailThemeLanguage {
  const normalized = convertDetectedLanguage(language ?? '')
  if (normalized === 'zhCN') return 'zh-CN'
  if (normalized === 'zhTW') return 'zh-TW'
  return 'en'
}

type EmailThemePreviewProps = {
  theme: EmailThemeId
}

export function EmailThemePreview(props: EmailThemePreviewProps) {
  const { t, i18n } = useTranslation()
  const [kind, setKind] = useState<EmailThemePreviewKind>('password_reset')
  const [lang, setLang] = useState<EmailThemeLanguage>(() =>
    defaultEmailThemeLanguage(i18n.resolvedLanguage || i18n.language)
  )
  const previewQuery = useQuery({
    queryKey: ['email-theme-preview', props.theme, kind, lang],
    queryFn: async () => {
      const response = requireServerSuccess(
        await getEmailThemePreview(props.theme, kind, lang)
      )
      if (!response.data) {
        throw createServerError(response, t('Failed to load email preview'))
      }
      return response.data
    },
    retry: false,
    meta: { errorToast: false },
  })

  let content: React.ReactNode
  if (previewQuery.isPending) {
    content = (
      <LoadingState
        message={t('Loading preview...')}
        className='min-h-[600px]'
      />
    )
  } else if (previewQuery.isError) {
    content = (
      <ErrorState
        title={t('Failed to load email preview')}
        onRetry={() => void previewQuery.refetch()}
        className='min-h-[600px]'
      />
    )
  } else if (previewQuery.data.format === 'html') {
    content = (
      <iframe
        title={t('Email preview')}
        srcDoc={previewQuery.data.content}
        sandbox=''
        className='h-[780px] w-full rounded-lg border bg-white'
      />
    )
  } else {
    content = (
      <pre
        aria-label={t('Email preview')}
        className='bg-muted/20 h-[780px] overflow-auto rounded-lg border p-4 font-mono text-xs leading-relaxed break-words whitespace-pre-wrap'
      >
        {previewQuery.data.content}
      </pre>
    )
  }

  return (
    <SettingsCard
      title={t('Preview')}
      description={t('Sample email for the selected template')}
      className='shadow-none'
    >
      <Tabs
        value={kind}
        onValueChange={(value) => {
          const nextKind = EMAIL_THEME_PREVIEW_KINDS.find(
            (option) => option.value === value
          )
          if (nextKind) setKind(nextKind.value)
        }}
        className='min-w-0 gap-4'
      >
        <TabsList
          aria-label={t('Template')}
          className='max-w-full flex-wrap justify-start group-data-horizontal/tabs:h-auto'
        >
          {EMAIL_THEME_PREVIEW_KINDS.map((option) => (
            <TabsTrigger key={option.value} value={option.value}>
              {t(option.labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>
        <div className='grid min-w-0 items-start gap-4 lg:grid-cols-[340px_minmax(0,1fr)]'>
          <EmailThemeCustomizer
            theme={props.theme}
            kind={kind}
            lang={lang}
            onLangChange={setLang}
          />
          <TabsContent value={kind} className='min-w-0'>
            {content}
          </TabsContent>
        </div>
      </Tabs>
    </SettingsCard>
  )
}
