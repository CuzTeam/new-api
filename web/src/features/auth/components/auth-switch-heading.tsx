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
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

export type AuthMode = 'sign-in' | 'sign-up'

type AuthSwitchHeadingProps = {
  active: AuthMode
}

/**
 * Shared Sign in / Sign up heading used by both auth pages. The current
 * page is plain text; the other side is the switch link.
 */
export function AuthSwitchHeading(props: AuthSwitchHeadingProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const signUpAvailable =
    status !== null &&
    !status.self_use_mode_enabled &&
    status.register_enabled !== false
  const inactiveClassName =
    'text-muted-foreground hover:text-foreground transition-colors'

  return (
    <h1 className='flex items-baseline justify-center gap-5 text-2xl font-semibold tracking-tight sm:justify-start'>
      {props.active === 'sign-in' ? (
        <span>{t('Sign in')}</span>
      ) : (
        <Link to='/sign-in' className={inactiveClassName}>
          {t('Sign in')}
        </Link>
      )}
      {props.active === 'sign-up' ? (
        <span>{t('Sign up')}</span>
      ) : (
        signUpAvailable && (
          <Link to='/sign-up' className={inactiveClassName}>
            {t('Sign up')}
          </Link>
        )
      )}
    </h1>
  )
}
