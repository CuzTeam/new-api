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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'
import {
  createServerError,
  requireServerSuccess,
} from '@/lib/server-error-message'

import {
  getEmailThemeCustomization,
  updateEmailThemeCustomization,
} from '../api'
import type {
  EmailThemeCustomizationImageField,
  EmailThemeCustomizationTextField,
  EmailThemeId,
  EmailThemeLanguage,
  EmailThemePreviewKind,
  UpdateEmailThemeCustomizationRequest,
} from '../types'

const EMAIL_THEME_LANGUAGES = [
  { value: 'en', label: 'English' },
  { value: 'zh-CN', label: '简体中文' },
  { value: 'zh-TW', label: '繁體中文' },
] as const satisfies ReadonlyArray<{
  value: EmailThemeLanguage
  label: string
}>

function customizationQueryKey(
  theme: EmailThemeId,
  kind: EmailThemePreviewKind,
  lang: EmailThemeLanguage
) {
  return ['email-theme-customization', theme, kind, lang] as const
}

type EmailThemeCustomizerProps = {
  theme: EmailThemeId
  kind: EmailThemePreviewKind
  lang: EmailThemeLanguage
  onLangChange: (lang: EmailThemeLanguage) => void
}

export function EmailThemeCustomizer(props: EmailThemeCustomizerProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [imageDrafts, setImageDrafts] = useState<
    Record<string, Record<string, string>>
  >({})
  const [textDrafts, setTextDrafts] = useState<
    Record<string, Record<string, string>>
  >({})
  const themeKindKey = `${props.theme}:${props.kind}`
  const themeKindLangKey = `${themeKindKey}:${props.lang}`

  const customizationQuery = useQuery({
    queryKey: customizationQueryKey(props.theme, props.kind, props.lang),
    queryFn: async () => {
      const response = requireServerSuccess(
        await getEmailThemeCustomization(props.theme, props.kind, props.lang)
      )
      if (!response.data) {
        throw createServerError(response, t('Failed to load template content'))
      }
      return response.data
    },
    retry: false,
    meta: { errorToast: false },
  })

  const updateMutation = useMutation({
    mutationFn: async (request: UpdateEmailThemeCustomizationRequest) => {
      const response = requireServerSuccess(
        await updateEmailThemeCustomization(request)
      )
      if (!response.data) {
        throw createServerError(response, t('Failed to save template content'))
      }
      return response.data
    },
    onSuccess: (data, request) => {
      queryClient.setQueryData(
        customizationQueryKey(request.theme, request.kind, request.lang),
        data
      )
      setImageDrafts((previous) => {
        const next = { ...previous }
        delete next[`${request.theme}:${request.kind}`]
        return next
      })
      setTextDrafts((previous) => {
        const next = { ...previous }
        delete next[`${request.theme}:${request.kind}:${request.lang}`]
        return next
      })
      void queryClient.invalidateQueries({
        queryKey: ['email-theme-preview', request.theme, request.kind],
      })
      void queryClient.invalidateQueries({
        queryKey: ['email-theme-customization'],
        predicate: (query) => {
          const [, theme, kind, lang] = query.queryKey
          return (
            theme === request.theme &&
            kind === request.kind &&
            lang !== request.lang
          )
        },
      })
      toast.success(t('Email template saved'))
    },
    onError: (error) =>
      handleServerError(error, t('Failed to save template content')),
    meta: { errorToast: false },
  })

  const data = customizationQuery.data
  const imageDraft = imageDrafts[themeKindKey] ?? {}
  const textDraft = textDrafts[themeKindLangKey] ?? {}
  const imageFields = data?.images ?? []
  const textFields = data?.texts ?? []
  const isDirty =
    imageFields.some(
      (field) =>
        (imageDraft[field.key] ?? (field.overridden ? field.value : '')) !==
        (field.overridden ? field.value : '')
    ) ||
    textFields.some(
      (field) => (textDraft[field.key] ?? field.value) !== field.value
    )
  const isSaving = updateMutation.isPending

  const handleImageChange = (
    field: EmailThemeCustomizationImageField,
    value: string
  ) => {
    const baseline = field.overridden ? field.value : ''
    setImageDrafts((previous) => {
      const current = { ...previous[themeKindKey] }
      if (value === baseline) {
        delete current[field.key]
      } else {
        current[field.key] = value
      }
      const next = { ...previous }
      if (Object.keys(current).length === 0) {
        delete next[themeKindKey]
      } else {
        next[themeKindKey] = current
      }
      return next
    })
  }

  const handleTextChange = (
    field: EmailThemeCustomizationTextField,
    value: string
  ) => {
    setTextDrafts((previous) => {
      const current = { ...previous[themeKindLangKey] }
      if (value === field.value) {
        delete current[field.key]
      } else {
        current[field.key] = value
      }
      const next = { ...previous }
      if (Object.keys(current).length === 0) {
        delete next[themeKindLangKey]
      } else {
        next[themeKindLangKey] = current
      }
      return next
    })
  }

  const handleSave = () => {
    if (!data || !isDirty || isSaving) return
    updateMutation.mutate({
      theme: props.theme,
      kind: props.kind,
      lang: props.lang,
      images: Object.fromEntries(
        data.images.map((field) => [
          field.key,
          imageDraft[field.key] ?? (field.overridden ? field.value : ''),
        ])
      ),
      texts: Object.fromEntries(
        data.texts.map((field) => [
          field.key,
          textDraft[field.key] ?? field.value,
        ])
      ),
    })
  }

  return (
    <aside
      aria-label={t('Template content')}
      className='flex min-w-0 flex-col gap-4 lg:max-h-[780px] lg:overflow-y-auto lg:pr-1'
    >
      <div className='flex min-w-0 flex-col gap-1'>
        <h3 className='text-sm font-semibold'>{t('Template content')}</h3>
        <p className='text-muted-foreground text-xs'>
          {t('Edit images and text for the selected theme and template.')}
        </p>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Template content is saved separately for each theme and template type.'
          )}
        </p>
      </div>

      <div className='flex min-w-32 flex-col gap-1.5'>
        <Label htmlFor='email-theme-language'>{t('Email language')}</Label>
        <Select
          items={EMAIL_THEME_LANGUAGES}
          value={props.lang}
          onValueChange={(value) => {
            const nextLanguage = EMAIL_THEME_LANGUAGES.find(
              (option) => option.value === value
            )
            if (nextLanguage) props.onLangChange(nextLanguage.value)
          }}
          disabled={isSaving}
        >
          <SelectTrigger
            id='email-theme-language'
            size='sm'
            aria-label={t('Email language')}
            className='w-full'
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {EMAIL_THEME_LANGUAGES.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {option.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>

      {customizationQuery.isPending ? (
        <LoadingState className='min-h-60' />
      ) : null}
      {customizationQuery.isError ? (
        <ErrorState
          title={t('Failed to load template content')}
          onRetry={() => void customizationQuery.refetch()}
          className='min-h-60'
        />
      ) : null}
      {!customizationQuery.isPending && !customizationQuery.isError ? (
        <form
          noValidate
          className='flex min-w-0 flex-col gap-4'
          onSubmit={(event) => {
            event.preventDefault()
            handleSave()
          }}
        >
          {imageFields.length > 0 ? (
            <section className='flex min-w-0 flex-col gap-3'>
              <h4 className='text-sm font-medium'>{t('Images')}</h4>
              {imageFields.map((field) => (
                <div key={field.key} className='flex min-w-0 flex-col gap-1.5'>
                  <Label htmlFor={`email-theme-image-${field.key}`}>
                    {t(field.label)}
                  </Label>
                  <Input
                    id={`email-theme-image-${field.key}`}
                    type='text'
                    inputMode='url'
                    autoComplete='off'
                    placeholder={field.default}
                    value={
                      imageDraft[field.key] ??
                      (field.overridden ? field.value : '')
                    }
                    onChange={(event) =>
                      handleImageChange(field, event.target.value)
                    }
                    disabled={isSaving}
                  />
                </div>
              ))}
            </section>
          ) : null}

          <section className='flex min-w-0 flex-col gap-3'>
            <h4 className='text-sm font-medium'>{t('Text')}</h4>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Placeholders are filled automatically. Keep the braces and variable names intact.'
              )}
            </p>
            {textFields.map((field) => (
              <div key={field.key} className='flex min-w-0 flex-col gap-1.5'>
                <Label htmlFor={`email-theme-text-${field.key}`}>
                  {t(field.label)}
                </Label>
                {field.multiline ? (
                  <Textarea
                    id={`email-theme-text-${field.key}`}
                    rows={3}
                    value={textDraft[field.key] ?? field.value}
                    onChange={(event) =>
                      handleTextChange(field, event.target.value)
                    }
                    disabled={isSaving}
                  />
                ) : (
                  <Input
                    id={`email-theme-text-${field.key}`}
                    autoComplete='off'
                    value={textDraft[field.key] ?? field.value}
                    onChange={(event) =>
                      handleTextChange(field, event.target.value)
                    }
                    disabled={isSaving}
                  />
                )}
              </div>
            ))}
          </section>

          <div className='lg:bg-card flex flex-wrap items-center justify-between gap-2 lg:sticky lg:bottom-0 lg:z-10 lg:pt-2'>
            {isDirty ? (
              <Badge variant='warning'>{t('Unsaved changes')}</Badge>
            ) : null}
            <Button type='submit' size='sm' disabled={!isDirty || isSaving}>
              {isSaving ? t('Saving...') : t('Save content')}
            </Button>
          </div>
        </form>
      ) : null}
    </aside>
  )
}
