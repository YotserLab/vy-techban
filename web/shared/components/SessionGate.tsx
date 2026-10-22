import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { api, getToken, setToken, type User } from '@shared/lib/api'
import { Login } from './Login'
import { InviteAccept } from './InviteAccept'

// SessionGate owns the auth lifecycle shared by every channel app:
// silent session restore, invite-accept public route, login screen,
// and logout. Children receive the session via render prop.
export type Session = {
  user: User
  scopes: string[]
  logout: () => Promise<void>
  hasScope: (scope?: string) => boolean
}

export function SessionGate({ children }: { children: (s: Session) => ReactNode }) {
  // Rota pública de aceite de convite, válida em qualquer canal:
  // /invite/{token} (backoffice), /portal/invite/{token} e /app/invite/{token}.
  const inviteToken =
    /^\/(?:(?:portal|app)\/)?invite\/([^/?#]+)/.exec(window.location.pathname)?.[1] ?? null
  const [authenticated, setAuthenticated] = useState<boolean | null>(null)
  const [user, setUser] = useState<User | null>(null)
  const [scopes, setScopes] = useState<string[]>([])

  const loadSession = useCallback(async () => {
    if (!getToken()) {
      setAuthenticated(false)
      return
    }
    try {
      const me = await api<{ user: User; scopes: string[] }>('/api/v1/auth/me')
      setUser(me.user)
      setScopes(me.scopes ?? [])
      setAuthenticated(true)
    } catch {
      setToken(null)
      setAuthenticated(false)
    }
  }, [])

  useEffect(() => { loadSession() }, [loadSession])

  const logout = async () => {
    try {
      await api('/api/v1/auth/logout', { method: 'POST' })
    } finally {
      setToken(null)
      setUser(null)
      setAuthenticated(false)
    }
  }

  if (inviteToken) {
    return <InviteAccept token={decodeURIComponent(inviteToken)} />
  }
  if (authenticated === null) {
    return <div className="flex min-h-screen items-center justify-center bg-ink-950 text-fg-500">Carregando…</div>
  }
  if (!authenticated || !user) {
    return <Login onSuccess={loadSession} />
  }
  return <>{children({
    user,
    scopes,
    logout,
    hasScope: (scope) => !scope || scopes.includes('*') || scopes.includes(scope),
  })}</>
}
