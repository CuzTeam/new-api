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
import { describe, expect, test } from 'vitest'

import {
  DEFAULT_AUTH_BACKGROUND_URL,
  isVideoAuthBackgroundUrl,
  isValidAuthPageBackground,
  normalizeAuthPageFormPosition,
  resolveAuthPageBackground,
} from '../auth-page'

describe('auth page background validation', () => {
  test.each([
    ['empty fallback', '', true],
    ['absolute https URL', 'https://cdn.example.com/login.jpg', true],
    [
      'absolute http URL with query',
      'http://cdn.example.com/login.mp4?token=abc',
      true,
    ],
    [
      'absolute https URL with explicit port',
      'https://cdn.example.com:8443/login.jpg',
      true,
    ],
    ['root relative asset', '/auth/login-bg.webp', true],
    ['missing slashes after scheme', 'https:cdn.example.com/login.jpg', false],
    ['empty authority', 'https:///cdn.example.com/login.jpg', false],
    ['hostname without value', 'https://:443/login.jpg', false],
    ['out of range port', 'https://cdn.example.com:99999/login.jpg', false],
    ['zero port', 'https://cdn.example.com:0/login.jpg', false],
    ['protocol relative URL', '//cdn.example.com/login.jpg', false],
    ['javascript URL', 'javascript:alert(1)', false],
    [
      'URL with credentials',
      'https://user:pass@cdn.example.com/login.jpg',
      false,
    ],
    ['embedded whitespace', 'https://cdn.example.com/login bg.jpg', false],
  ])('%s', (_name, value, expected) => {
    expect(isValidAuthPageBackground(value)).toBe(expected)
  })

  test('resolves invalid configured backgrounds to the default clip', () => {
    expect(resolveAuthPageBackground('https://:443/login.jpg')).toBe(
      DEFAULT_AUTH_BACKGROUND_URL
    )
    expect(resolveAuthPageBackground('/auth/custom.jpg')).toBe(
      '/auth/custom.jpg'
    )
  })

  test('detects video backgrounds by extension before query and hash', () => {
    expect(isVideoAuthBackgroundUrl('/auth/bg.mp4?token=abc')).toBe(true)
    expect(isVideoAuthBackgroundUrl('https://cdn.example.com/bg.WEBM')).toBe(
      true
    )
    expect(isVideoAuthBackgroundUrl('https://cdn.example.com/bg.jpg')).toBe(
      false
    )
  })

  test('normalizes form positions independently', () => {
    expect(normalizeAuthPageFormPosition('right')).toBe('right')
    expect(normalizeAuthPageFormPosition('left')).toBe('left')
    expect(normalizeAuthPageFormPosition('center')).toBe('left')
  })
})
