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
import type { ReactNode } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
import {
  PasswordConfirmationStatus,
  PasswordStrength,
} from '@/components/password-strength'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { AUTH_INPUT_CLASS } from '@/features/auth/components/auth-form-classes'

import type { SignUpFormValues } from '../types'

type SignUpVerifyFieldsProps = {
  form: UseFormReturn<SignUpFormValues>
  verificationCode: string
  onVerificationCodeChange: (code: string) => void
  onSendCode: () => void
  sendCodeDisabled: boolean
  isSendingCode: boolean
  verificationCodeAction: ReactNode
}

export function SignUpVerifyFields(props: SignUpVerifyFieldsProps) {
  const { t } = useTranslation()

  return (
    <div className='grid gap-6'>
      <FormField
        control={props.form.control}
        name='email'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Email')}</FormLabel>
            <FormControl>
              <Input
                type='email'
                autoComplete='email'
                placeholder={t('name@example.com')}
                className={AUTH_INPUT_CLASS}
                {...field}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />

      <div className='grid gap-2'>
        <div className='flex items-center justify-between gap-3'>
          <Label htmlFor='sign-up-verification-code'>
            {t('Verification code')}
          </Label>
          <Button
            type='button'
            variant='link'
            size='sm'
            disabled={props.sendCodeDisabled}
            onClick={props.onSendCode}
            aria-label={props.isSendingCode ? t('Send code') : undefined}
            className='text-muted-foreground hover:text-foreground h-auto p-0 text-sm font-normal'
          >
            {props.verificationCodeAction}
          </Button>
        </div>
        <Input
          id='sign-up-verification-code'
          name='verificationCode'
          autoComplete='one-time-code'
          inputMode='numeric'
          placeholder={t('Verification code')}
          value={props.verificationCode}
          onChange={(event) =>
            props.onVerificationCodeChange(event.target.value)
          }
          className={AUTH_INPUT_CLASS}
        />
      </div>
    </div>
  )
}

type SignUpAccountFieldsProps = {
  form: UseFormReturn<SignUpFormValues>
}

export function SignUpAccountFields(props: SignUpAccountFieldsProps) {
  const { t } = useTranslation()
  const passwordValue =
    useWatch({ control: props.form.control, name: 'password' }) ?? ''
  const confirmationValue =
    useWatch({ control: props.form.control, name: 'confirmPassword' }) ?? ''

  return (
    <div className='grid gap-6'>
      <FormField
        control={props.form.control}
        name='username'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Username')}</FormLabel>
            <FormControl>
              <Input
                autoComplete='username'
                placeholder={t('Enter your username')}
                className={AUTH_INPUT_CLASS}
                {...field}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={props.form.control}
        name='password'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Password')}</FormLabel>
            <FormControl describedBy='sign-up-password-strength'>
              <PasswordInput
                placeholder={t('Enter password (8–128 characters)')}
                autoComplete='new-password'
                inputClassName={AUTH_INPUT_CLASS}
                {...field}
              />
            </FormControl>
            <PasswordStrength
              id='sign-up-password-strength'
              value={field.value}
              quietWhenEmpty
              compact
            />
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={props.form.control}
        name='confirmPassword'
        render={({ field, fieldState }) => (
          <FormItem>
            <FormLabel>{t('Confirm password')}</FormLabel>
            <FormControl describedBy='sign-up-password-confirmation-status'>
              <PasswordInput
                placeholder={t('Confirm password')}
                autoComplete='new-password'
                inputClassName={AUTH_INPUT_CLASS}
                {...field}
              />
            </FormControl>
            <PasswordConfirmationStatus
              id='sign-up-password-confirmation-status'
              password={passwordValue}
              confirmation={confirmationValue}
              hasFieldError={!!fieldState.error}
            />
            <FormMessage />
          </FormItem>
        )}
      />
    </div>
  )
}

type SignUpReviewSummaryProps = {
  form: UseFormReturn<SignUpFormValues>
  showEmail: boolean
}

export function SignUpReviewSummary(props: SignUpReviewSummaryProps) {
  const { t } = useTranslation()
  const email = useWatch({ control: props.form.control, name: 'email' }) ?? ''
  const username =
    useWatch({ control: props.form.control, name: 'username' }) ?? ''

  return (
    <dl className='divide-border border-border divide-y rounded-md border'>
      {props.showEmail && (
        <div className='flex items-center justify-between gap-3 px-3 py-2'>
          <dt className='text-muted-foreground text-xs'>{t('Email')}</dt>
          <dd className='min-w-0 truncate text-sm font-medium'>{email}</dd>
        </div>
      )}
      <div className='flex items-center justify-between gap-3 px-3 py-2'>
        <dt className='text-muted-foreground text-xs'>{t('Username')}</dt>
        <dd className='min-w-0 truncate text-sm font-medium'>{username}</dd>
      </div>
      <div className='flex items-center justify-between gap-3 px-3 py-2'>
        <dt className='text-muted-foreground text-xs'>{t('Password')}</dt>
        <dd className='text-sm font-medium tracking-widest'>••••••••••••</dd>
      </div>
    </dl>
  )
}
