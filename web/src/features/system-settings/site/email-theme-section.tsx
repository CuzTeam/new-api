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
import { useMemo } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { cn } from '@/lib/utils'

import { FormDirtyIndicator } from '../components/form-dirty-indicator'
import { FormNavigationGuard } from '../components/form-navigation-guard'
import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'
import type { EmailThemeId } from '../types'
import { EmailThemePreview } from './email-theme-preview'

const EMAIL_THEME_OPTIONS = [
  { value: 'plain', label: 'Plain' },
  { value: 'barebone', label: 'Barebone' },
  { value: 'matte', label: 'Matte' },
  { value: 'protocol', label: 'Protocol' },
  { value: 'studio', label: 'Studio' },
] as const satisfies ReadonlyArray<{
  value: EmailThemeId
  label: string
}>

type EmailThemeFormValues = {
  EmailTheme: EmailThemeId
}

type EmailThemeSectionProps = {
  defaultValue: string
}

function normalizeEmailTheme(value: string): EmailThemeId {
  return EMAIL_THEME_OPTIONS.some((option) => option.value === value)
    ? (value as EmailThemeId)
    : 'plain'
}

export function EmailThemeSection(props: EmailThemeSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const initialTheme = normalizeEmailTheme(props.defaultValue)
  const defaultValues = useMemo(
    () => ({ EmailTheme: initialTheme }),
    [initialTheme]
  )

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<EmailThemeFormValues>({
      defaultValues,
      onSubmit: async (_data, changedFields) => {
        const theme = changedFields.EmailTheme
        if (typeof theme !== 'string') return
        await updateOption.mutateAsync({ key: 'EmailTheme', value: theme })
      },
    })

  const selectedTheme =
    useWatch({ control: form.control, name: 'EmailTheme' }) ?? initialTheme
  const isSaving = isSubmitting || updateOption.isPending

  return (
    <>
      <FormNavigationGuard when={isDirty} />

      <SettingsSection title={t('Email Theme')} className='min-w-0'>
        <Form {...form}>
          <SettingsForm onSubmit={handleSubmit}>
            <SettingsPageFormActions
              onSave={handleSubmit}
              onReset={handleReset}
              isSaving={isSaving}
              isResetDisabled={!isDirty}
            />
            <FormDirtyIndicator isDirty={isDirty} />
            <FormField
              control={form.control}
              name='EmailTheme'
              render={({ field }) => (
                <FormItem data-settings-form-span='full'>
                  <FormLabel>{t('Theme')}</FormLabel>
                  <FormControl>
                    <RadioGroup
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isSaving}
                      aria-label={t('Theme')}
                      className='grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3'
                    >
                      {EMAIL_THEME_OPTIONS.map((option) => (
                        <Label
                          key={option.value}
                          htmlFor={`email-theme-${option.value}`}
                          className={cn(
                            'hover:bg-muted/30 flex cursor-pointer items-center gap-3 rounded-lg border p-4 font-normal',
                            field.value === option.value && 'border-primary'
                          )}
                        >
                          <RadioGroupItem
                            value={option.value}
                            id={`email-theme-${option.value}`}
                          />
                          <span className='flex min-w-0 flex-wrap items-center gap-2'>
                            <span>{option.label}</span>
                            {option.value === 'plain' ? (
                              <Badge variant='secondary'>
                                {t('Plain text')}
                              </Badge>
                            ) : null}
                          </span>
                        </Label>
                      ))}
                    </RadioGroup>
                  </FormControl>
                  <FormDescription>
                    {t('Choose the theme applied to all outbound emails.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsForm>
        </Form>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Email footers use the existing Footer setting under Site & Branding → System Information.'
          )}
        </p>
        <EmailThemePreview theme={selectedTheme} />
      </SettingsSection>
    </>
  )
}
