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
import { Link } from '@tanstack/react-router'
import { Pause, Play } from 'lucide-react'
import { useReducedMotion } from 'motion/react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { cn } from '@/lib/utils'

import {
  DEFAULT_AUTH_BACKGROUND_POSTER_URL,
  DEFAULT_AUTH_BACKGROUND_URL,
  isVideoAuthBackgroundUrl,
  normalizeAuthPageFormPosition,
  resolveAuthPageBackground,
} from '../lib/auth-page'
import { AuthSwitchHeading, type AuthMode } from './auth-switch-heading'

type AuthSplitLayoutProps = {
  children: ReactNode
  /** Completed fraction of the registration flow (0–1). */
  progress?: number
  /** Renders the shared Sign in / Sign up switch above the form. */
  mode?: AuthMode
}

/**
 * Two-column auth shell adapted from the current shadcn login-02 block.
 * Each auth page can configure its own background media and desktop form
 * side; the media is hidden below `lg`. Auth pages stay dark to match the
 * default footage.
 */
export function AuthSplitLayout(props: AuthSplitLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo } = useSystemConfig()
  const { status } = useStatus()
  const shouldReduceMotion = useReducedMotion()
  const videoRef = useRef<HTMLVideoElement>(null)
  const [playingBackgroundUrl, setPlayingBackgroundUrl] = useState<
    string | null
  >(null)
  const progress = Math.min(1, Math.max(0, props.progress ?? 0))
  const showProgress = props.progress !== undefined

  let configuredBackground: string | undefined
  let configuredPosition: string | undefined
  if (props.mode === 'sign-in') {
    configuredBackground = status?.login_page_background
    configuredPosition = status?.login_page_form_position
  } else if (props.mode === 'sign-up') {
    configuredBackground = status?.register_page_background
    configuredPosition = status?.register_page_form_position
  }
  const backgroundUrl = resolveAuthPageBackground(configuredBackground)
  const formOnRight =
    normalizeAuthPageFormPosition(configuredPosition) === 'right'
  const isVideoBackground = isVideoAuthBackgroundUrl(backgroundUrl)
  const isDefaultBackground = backgroundUrl === DEFAULT_AUTH_BACKGROUND_URL
  const isBackgroundPlaying = playingBackgroundUrl === backgroundUrl

  useEffect(() => {
    if (!shouldReduceMotion) return
    const video = videoRef.current
    if (!video || video.paused) return
    video.pause()
  }, [shouldReduceMotion, backgroundUrl])

  const toggleBackgroundPlayback = () => {
    const video = videoRef.current
    if (!video) return
    if (video.paused) {
      void video.play().catch(() => {})
    } else {
      video.pause()
    }
  }

  return (
    <div
      data-slot='auth-split-layout'
      className='dark bg-background text-foreground min-h-svh'
    >
      <div className='grid min-h-svh lg:grid-cols-2'>
        <div
          data-slot='auth-split-form-column'
          className={cn(
            'relative flex min-h-svh flex-col p-6 md:p-10',
            formOnRight ? 'lg:order-2' : 'lg:order-1'
          )}
        >
          {showProgress && (
            <div
              role='progressbar'
              aria-label={t('Registration progress')}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(progress * 100)}
              className='bg-border absolute inset-x-0 top-0 h-0.5 overflow-hidden'
            >
              <div
                className='bg-foreground h-full transition-[width] duration-300'
                style={{ width: `${progress * 100}%` }}
              />
            </div>
          )}

          <div className='relative z-10 flex items-center justify-between gap-4'>
            <Link
              to='/'
              className='flex w-fit items-center gap-2 text-sm font-medium'
            >
              <img
                src={logo}
                alt=''
                aria-hidden='true'
                className='size-6 rounded-md object-contain'
              />
              <span className='max-w-[14rem] truncate'>{systemName}</span>
            </Link>
            <LanguageSwitcher />
          </div>

          <main className='flex flex-1 items-center justify-center py-8'>
            <div className='flex w-full max-w-xs flex-col gap-6'>
              {props.mode && <AuthSwitchHeading active={props.mode} />}
              {props.children}
            </div>
          </main>
        </div>

        <div
          data-slot='auth-split-media-column'
          className={cn(
            'bg-muted relative hidden overflow-hidden lg:block',
            formOnRight ? 'lg:order-1' : 'lg:order-2'
          )}
        >
          <div aria-hidden='true' className='absolute inset-0'>
            {isVideoBackground ? (
              <video
                key={backgroundUrl}
                ref={videoRef}
                src={backgroundUrl}
                poster={
                  isDefaultBackground
                    ? DEFAULT_AUTH_BACKGROUND_POSTER_URL
                    : undefined
                }
                width={1440}
                height={900}
                autoPlay={!shouldReduceMotion}
                loop
                muted
                playsInline
                preload='metadata'
                tabIndex={-1}
                onPlay={() => setPlayingBackgroundUrl(backgroundUrl)}
                onPause={() =>
                  setPlayingBackgroundUrl((current) =>
                    current === backgroundUrl ? null : current
                  )
                }
                className={cn(
                  'absolute inset-0 h-full w-full object-cover',
                  isDefaultBackground ? 'object-[66%_50%]' : 'object-center'
                )}
              />
            ) : (
              <img
                src={backgroundUrl}
                alt=''
                width={1440}
                height={900}
                className='absolute inset-0 h-full w-full object-cover object-center'
              />
            )}
          </div>

          {isVideoBackground && (
            <Button
              type='button'
              variant='secondary'
              size='icon'
              aria-label={
                isBackgroundPlaying
                  ? t('Pause background video')
                  : t('Play background video')
              }
              onClick={toggleBackgroundPlayback}
              className='absolute right-4 bottom-4 z-10 rounded-full'
            >
              {isBackgroundPlaying ? (
                <Pause aria-hidden='true' />
              ) : (
                <Play aria-hidden='true' />
              )}
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
