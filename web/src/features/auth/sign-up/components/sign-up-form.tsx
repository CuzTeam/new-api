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
import { zodResolver } from '@hookform/resolvers/zod'
import { Link, useLocation } from '@tanstack/react-router'
import { Loader2 } from 'lucide-react'
import {
  useEffect,
  useMemo,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Turnstile } from '@/components/turnstile'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { register, wechatLoginByCode } from '@/features/auth/api'
import { AuthSplitLayout } from '@/features/auth/components/auth-split-layout'
import { LegalConsent } from '@/features/auth/components/legal-consent'
import { OAuthProviders } from '@/features/auth/components/oauth-providers'
import { registerFormSchema } from '@/features/auth/constants'
import { useAuthRedirect } from '@/features/auth/hooks/use-auth-redirect'
import { useEmailVerification } from '@/features/auth/hooks/use-email-verification'
import { useTurnstile } from '@/features/auth/hooks/use-turnstile'
import {
  getAffiliateCode,
  saveAffiliateCode,
} from '@/features/auth/lib/storage'
import { isValidEmail } from '@/features/auth/lib/validation'
import { useStatus } from '@/hooks/use-status'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'
import { createServerError } from '@/lib/server-error-message'

import type { SignUpFormValues, SignUpStep } from '../types'
import {
  SignUpAccountFields,
  SignUpReviewSummary,
  SignUpVerifyFields,
} from './sign-up-step-fields'

export function SignUpForm() {
  const { t } = useTranslation()
  const location = useLocation()
  const prefill = useMemo(() => {
    const params = new URLSearchParams(location.searchStr)
    return {
      email: params.get('email')?.trim() ?? '',
      code: params.get('code')?.trim() ?? '',
    }
  }, [location.searchStr])
  const [step, setStep] = useState<SignUpStep | null>(null)
  const [isLoading, setIsLoading] = useState(false)
  const [verificationCode, setVerificationCode] = useState(prefill.code)
  const [agreedToLegal, setAgreedToLegal] = useState(false)
  const [wechatCode, setWeChatCode] = useState('')
  const [isWeChatDialogOpen, setIsWeChatDialogOpen] = useState(false)
  const [isWeChatSubmitting, setIsWeChatSubmitting] = useState(false)
  const legalConsentErrorMessage = t('Please agree to the legal terms first')

  const { status } = useStatus()
  const {
    isTurnstileEnabled,
    turnstileReady,
    turnstileWidgetKey,
    turnstileProps,
    consumeTurnstileToken,
  } = useTurnstile()
  const { redirectToLogin, handleLoginResult } = useAuthRedirect()
  const {
    isSending: isSendingCode,
    secondsLeft,
    isActive,
    sendCode,
  } = useEmailVerification(consumeTurnstileToken)

  const form = useForm<SignUpFormValues>({
    resolver: zodResolver(registerFormSchema),
    defaultValues: {
      username: '',
      email: prefill.email,
      password: '',
      confirmPassword: '',
    },
  })
  const emailValue = form.watch('email') ?? ''

  const registrationEnabled =
    status?.register_enabled ?? status?.data?.register_enabled ?? true
  const passwordRegisterEnabled =
    status?.password_register_enabled ??
    status?.data?.password_register_enabled ??
    true
  const emailVerificationRequired =
    status?.email_verification ?? status?.data?.email_verification ?? false
  const hasUserAgreement = Boolean(status?.user_agreement_enabled)
  const hasPrivacyPolicy = Boolean(status?.privacy_policy_enabled)
  const requiresLegalConsent = hasUserAgreement || hasPrivacyPolicy
  const oauthRegisterEnabled =
    status?.oauth_register_enabled ??
    status?.data?.oauth_register_enabled ??
    true
  const hasWeChatLogin = Boolean(status?.wechat_login)

  const steps: SignUpStep[] = emailVerificationRequired
    ? ['verify', 'account', 'review']
    : ['account', 'review']
  const activeStep: SignUpStep =
    step && steps.includes(step) ? step : (steps[0] ?? 'account')
  const activeIndex = Math.max(0, steps.indexOf(activeStep))
  const isFirstStep = activeIndex === 0
  const submitDisabled =
    isLoading ||
    isSendingCode ||
    (requiresLegalConsent && !agreedToLegal) ||
    !turnstileReady

  const wechatQrCodeUrl = useMemo(() => {
    return (
      status?.wechat_qrcode ||
      status?.wechat_qr_code ||
      status?.wechat_qrcode_image_url ||
      status?.wechat_qr_code_image_url ||
      status?.wechat_account_qrcode_image_url ||
      status?.WeChatAccountQRCodeImageURL ||
      status?.data?.wechat_qrcode ||
      status?.data?.WeChatAccountQRCodeImageURL ||
      ''
    )
  }, [status])

  useEffect(() => {
    if (requiresLegalConsent) {
      setAgreedToLegal(false)
    } else {
      setAgreedToLegal(true)
    }
  }, [requiresLegalConsent])

  useEffect(() => {
    const aff = new URLSearchParams(window.location.search).get('aff')?.trim()
    if (aff) {
      saveAffiliateCode(aff)
    }
  }, [])

  useEffect(() => {
    if (prefill.email) {
      form.setValue('email', prefill.email, { shouldDirty: false })
    }
    if (prefill.code) {
      setVerificationCode(prefill.code)
    }
  }, [form, prefill.code, prefill.email])

  async function handleAdvance() {
    if (activeStep === 'verify') {
      if (!emailValue.trim()) {
        toast.error(t('Please enter your email'))
        return
      }
      if (!isValidEmail(emailValue.trim())) {
        toast.error(t('Please enter a valid email address'))
        return
      }
      if (!verificationCode.trim()) {
        toast.error(t('Please enter the verification code'))
        return
      }
      if (requiresLegalConsent && !agreedToLegal) {
        toast.error(legalConsentErrorMessage)
        return
      }
    }

    if (activeStep === 'account') {
      if (requiresLegalConsent && !agreedToLegal) {
        toast.error(legalConsentErrorMessage)
        return
      }
      const valid = await form.trigger([
        'username',
        'password',
        'confirmPassword',
      ])
      if (!valid) return
    }

    const nextStep = steps[activeIndex + 1]
    if (nextStep) setStep(nextStep)
  }

  async function onSubmit(data: SignUpFormValues) {
    if (
      !registrationEnabled ||
      !passwordRegisterEnabled ||
      isSendingCode ||
      isLoading
    ) {
      return
    }
    if (requiresLegalConsent && !agreedToLegal) {
      toast.error(legalConsentErrorMessage)
      return
    }

    if (emailVerificationRequired) {
      if (!data.email) {
        toast.error(t('Please enter your email'))
        return
      }
      if (!verificationCode) {
        toast.error(t('Please enter the verification code'))
        return
      }
    }

    const turnstileToken = consumeTurnstileToken()
    if (turnstileToken === null) return

    setIsLoading(true)
    try {
      const res = await register({
        username: data.username,
        password: data.password,
        email: data.email || undefined,
        verification_code: verificationCode || undefined,
        aff_code: getAffiliateCode(),
        turnstile: turnstileToken,
      })

      if (res?.success) {
        toast.success(t('Account created! Please sign in'))
        redirectToLogin()
      } else {
        handleServerError(createServerError(res, t('Failed to create account')))
      }
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error, t('Failed to create account'))
      )
    } finally {
      setIsLoading(false)
    }
  }

  function handleFormSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitDisabled) return
    if (activeStep === 'review') {
      void form.handleSubmit(onSubmit)(event)
      return
    }
    void handleAdvance()
  }

  function handleBack() {
    if (activeIndex === 0) return
    setStep(steps[activeIndex - 1] ?? steps[0] ?? null)
  }

  function handleOpenWeChatDialog() {
    if (requiresLegalConsent && !agreedToLegal) {
      toast.error(legalConsentErrorMessage)
      return
    }
    setIsWeChatDialogOpen(true)
  }

  function handleWeChatDialogChange(open: boolean) {
    setIsWeChatDialogOpen(open)
    if (!open) {
      setWeChatCode('')
      setIsWeChatSubmitting(false)
    }
  }

  async function handleWeChatLogin() {
    if (!wechatCode.trim()) {
      toast.error(t('Please enter the verification code'))
      return
    }

    setIsWeChatSubmitting(true)
    try {
      const res = await wechatLoginByCode(wechatCode)
      if (res?.success) {
        handleWeChatDialogChange(false)
        if (await handleLoginResult(res.data)) {
          toast.success(t('Signed in via WeChat'))
        }
      } else {
        handleServerError(createServerError(res, t('Login failed')))
      }
    } catch (error: unknown) {
      handleServerError(
        new AuthOperationError(t('Login failed'), undefined, { cause: error })
      )
    } finally {
      setIsWeChatSubmitting(false)
    }
  }

  let verificationCodeAction: ReactNode = t('Send code')
  if (isActive) {
    verificationCodeAction = t('Resend ({{seconds}}s)', {
      seconds: secondsLeft,
    })
  } else if (isSendingCode) {
    verificationCodeAction = (
      <Loader2 className='size-4 animate-spin' aria-hidden='true' />
    )
  }

  let subtitle = ''
  if (activeStep === 'verify') {
    subtitle = t('Enter your email below to create your account.')
  } else if (activeStep === 'account') {
    subtitle = t('Choose a username and a strong password.')
  } else {
    subtitle = t('Review your details and create your account.')
  }

  const wechatDialog = hasWeChatLogin ? (
    <Dialog
      open={isWeChatDialogOpen}
      onOpenChange={handleWeChatDialogChange}
      title={t('WeChat sign in')}
      description={t(
        'Scan the QR code to follow the official account and reply with “验证码” to receive your verification code.'
      )}
      contentClassName='max-w-sm'
      headerClassName='text-left'
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => handleWeChatDialogChange(false)}
            disabled={isWeChatSubmitting}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={handleWeChatLogin}
            disabled={
              isWeChatSubmitting ||
              !wechatCode.trim() ||
              (requiresLegalConsent && !agreedToLegal)
            }
            className='gap-2'
          >
            {isWeChatSubmitting ? (
              <Loader2 className='h-4 w-4 animate-spin' />
            ) : null}
            {t('Confirm')}
          </Button>
        </>
      }
    >
      {wechatQrCodeUrl ? (
        <div className='flex justify-center'>
          <img
            src={wechatQrCodeUrl}
            alt={t('WeChat login QR code')}
            className='h-40 w-40 rounded-md border object-contain'
          />
        </div>
      ) : (
        <p className='text-muted-foreground text-sm'>
          {t('QR code is not configured. Please contact support.')}
        </p>
      )}
      <div className='grid gap-2'>
        <Label htmlFor='wechat-code'>{t('Verification code')}</Label>
        <Input
          id='wechat-code'
          placeholder={t('Enter the verification code')}
          value={wechatCode}
          onChange={(event) => setWeChatCode(event.target.value)}
          autoComplete='one-time-code'
        />
      </div>
    </Dialog>
  ) : null

  function renderSignInPrompt() {
    return (
      <p className='text-muted-foreground text-center text-sm text-balance'>
        {t('Already have an account?')}{' '}
        <Link
          to='/sign-in'
          className='hover:text-foreground underline underline-offset-4'
        >
          {t('Sign in')}
        </Link>
      </p>
    )
  }

  if (!registrationEnabled) {
    return (
      <AuthSplitLayout>
        <div className='flex w-full flex-col gap-6'>
          <h1 className='text-center text-2xl font-bold'>
            {t('Create an account')}
          </h1>
          <Alert>
            <AlertDescription>
              {t('New user registration has been disabled by administrator')}
            </AlertDescription>
          </Alert>
          {renderSignInPrompt()}
        </div>
      </AuthSplitLayout>
    )
  }

  if (!passwordRegisterEnabled) {
    return (
      <AuthSplitLayout>
        <div className='flex w-full flex-col gap-6'>
          <h1 className='text-center text-2xl font-bold'>
            {t('Create an account')}
          </h1>
          <Alert>
            <AlertDescription>
              {t(
                'Password registration has been disabled by administrator, please use third-party account verification'
              )}
            </AlertDescription>
          </Alert>
          <LegalConsent
            status={status}
            checked={agreedToLegal}
            onCheckedChange={setAgreedToLegal}
            variant='plain'
          />
          {oauthRegisterEnabled && (
            <OAuthProviders
              status={status}
              variant='plain'
              disabled={isLoading || (requiresLegalConsent && !agreedToLegal)}
              onWeChatLogin={
                hasWeChatLogin ? handleOpenWeChatDialog : undefined
              }
              isWeChatLoading={isWeChatSubmitting}
            />
          )}
          {renderSignInPrompt()}
          {wechatDialog}
        </div>
      </AuthSplitLayout>
    )
  }

  return (
    <AuthSplitLayout progress={(activeIndex + 1) / steps.length}>
      <Form {...form}>
        <form
          onSubmit={handleFormSubmit}
          noValidate
          className='flex w-full flex-col gap-6'
        >
          <div className='flex flex-col items-center gap-1 text-center'>
            <h1 className='text-2xl font-bold'>{t('Create an account')}</h1>
            <p className='text-muted-foreground text-sm text-balance'>
              {subtitle}
            </p>
          </div>

          {activeStep === 'verify' && (
            <SignUpVerifyFields
              form={form}
              verificationCode={verificationCode}
              onVerificationCodeChange={setVerificationCode}
              onSendCode={() => void sendCode(emailValue)}
              sendCodeDisabled={
                isLoading ||
                isSendingCode ||
                isActive ||
                !emailValue ||
                !turnstileReady
              }
              isSendingCode={isSendingCode}
              verificationCodeAction={verificationCodeAction}
            />
          )}

          {activeStep === 'account' && <SignUpAccountFields form={form} />}

          {activeStep === 'review' && (
            <SignUpReviewSummary
              form={form}
              showEmail={emailVerificationRequired}
            />
          )}

          {isTurnstileEnabled && (
            <div className='flex justify-center'>
              <Turnstile key={turnstileWidgetKey} {...turnstileProps} />
            </div>
          )}

          {isFirstStep && (
            <LegalConsent
              status={status}
              checked={agreedToLegal}
              onCheckedChange={setAgreedToLegal}
              variant='plain'
            />
          )}

          <Button
            type='submit'
            disabled={submitDisabled}
            className='bg-foreground text-background hover:bg-foreground/90 h-9 w-full rounded-md'
          >
            {isLoading ? (
              <Loader2 className='size-4 animate-spin' aria-hidden='true' />
            ) : null}
            {activeStep === 'review' ? t('Create account') : t('Continue')}
          </Button>

          {!isFirstStep && (
            <Button
              type='button'
              variant='link'
              size='sm'
              disabled={isLoading}
              onClick={handleBack}
              className='text-muted-foreground hover:text-foreground mx-auto h-auto p-0 text-sm font-normal'
            >
              {t('Back')}
            </Button>
          )}

          {isFirstStep && oauthRegisterEnabled && (
            <OAuthProviders
              status={status}
              variant='plain'
              disabled={isLoading || (requiresLegalConsent && !agreedToLegal)}
              onWeChatLogin={
                hasWeChatLogin ? handleOpenWeChatDialog : undefined
              }
              isWeChatLoading={isWeChatSubmitting}
            />
          )}

          {isFirstStep && renderSignInPrompt()}
        </form>
      </Form>
      {wechatDialog}
    </AuthSplitLayout>
  )
}
