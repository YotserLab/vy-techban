import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, test, vi, beforeEach, afterEach } from 'vitest'
import { App } from './App'
import { setToken } from '@shared/lib/api'

const mockModules = [
  { id: 'core', label: 'TechBan Core', status: 'implemented', path: '/api/v1/platform/modules/core' },
  { id: 'backoffice', label: 'Backoffice PSP', status: 'implemented', path: '/api/v1/platform/modules/backoffice' },
]

const mockMe = {
  user: { id: 'u1', providerId: 'p1', email: 'a@vy.local', name: 'Admin', role: 'provider_admin', status: 'active' },
  scopes: ['directory:read', 'directory:write', 'partners:read', 'users:read', 'audit:read'],
}

function mockFetch() {
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    const data = url.includes('/platform/modules') ? { modules: mockModules }
      : url.includes('/auth/me') ? mockMe
      : {}
    return Promise.resolve({ ok: true, json: () => Promise.resolve(data) } as Response)
  }))
}

beforeEach(() => { localStorage.clear() })
afterEach(() => { vi.unstubAllGlobals() })

describe('App', () => {
  test('shows login when unauthenticated', async () => {
    mockFetch()
    render(<App />)
    await waitFor(() => expect(screen.getByText('Acesso com as credenciais do seu tenant.')).toBeInTheDocument())
  })

  test('shows dashboard when authenticated', async () => {
    setToken('fake-token')
    mockFetch()
    render(<App />)
    await waitFor(() => expect(screen.getByText('TechBan Core')).toBeInTheDocument())
    expect(screen.getByText('a@vy.local')).toBeInTheDocument()
  })
})
