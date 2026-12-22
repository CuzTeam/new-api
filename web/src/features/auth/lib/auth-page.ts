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
export const DEFAULT_AUTH_BACKGROUND_URL = '/auth/guided-registration.mp4'
export const DEFAULT_AUTH_BACKGROUND_POSTER_URL =
  '/auth/guided-registration-poster.jpg'

export type AuthFormPosition = 'left' | 'right'

export function isValidAuthPageBackground(value: string): boolean {
  if (value === '') return true
  if (value !== value.trim()) return false
  for (const character of value) {
    const codePoint = character.codePointAt(0) ?? 0
    if (
      codePoint <= 0x1f ||
      codePoint === 0x7f ||
      /\s/.test(character) ||
      character === '\\'
    ) {
      return false
    }
  }
  if (value.startsWith('/')) return !value.startsWith('//')
  if (!/^https?:\/\//i.test(value)) return false
  const authority = value.slice(value.indexOf('://') + 3).split(/[/?#]/, 1)[0]
  if (!authority || authority.startsWith(':') || authority.includes('@')) {
    return false
  }

  try {
    const url = new URL(value)
    if (
      (url.protocol !== 'http:' && url.protocol !== 'https:') ||
      url.hostname.length === 0 ||
      url.username !== '' ||
      url.password !== ''
    ) {
      return false
    }
    if (url.port !== '') {
      const port = Number(url.port)
      if (!Number.isInteger(port) || port < 1 || port > 65535) return false
    }
    return true
  } catch {
    return false
  }
}

export function resolveAuthPageBackground(
  value: string | null | undefined
): string {
  if (typeof value !== 'string' || value === '') {
    return DEFAULT_AUTH_BACKGROUND_URL
  }
  return isValidAuthPageBackground(value) ? value : DEFAULT_AUTH_BACKGROUND_URL
}

export function isVideoAuthBackgroundUrl(value: string): boolean {
  const path = value.split(/[?#]/, 1)[0]
  return /\.(mp4|m4v|mov|webm|ogv)$/i.test(path)
}

export function normalizeAuthPageFormPosition(
  value: string | null | undefined
): AuthFormPosition {
  return typeof value === 'string' && value === 'right' ? 'right' : 'left'
}
