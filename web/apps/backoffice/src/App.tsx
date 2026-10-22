import { useCallback, useEffect, useState } from 'react'
import {
  LayoutDashboard,
  Waypoints,
  Contact,
  Handshake,
  Users as UsersIcon,
  Briefcase,
  Package,
  KanbanSquare,
  Landmark,
  Boxes,
  Settings as SettingsIcon,
  ScrollText,
} from 'lucide-react'
import { api, getToken, setToken, type Metrics, type User } from '@shared/lib/api'
import { Login } from '@shared/components/Login'
import { InviteAccept } from '@shared/components/InviteAccept'
import { AppShell, type NavGroup } from '@shared/components/AppShell'
import { StatCard } from '@shared/components/StatCard'
import { ModuleCard } from '@shared/components/ModuleCard'
import { StatusWidget } from '@shared/components/StatusWidget'
import { Directory } from '@shared/sections/Directory'
import { Partners } from '@shared/sections/Partners'
import { Users } from '@shared/sections/Users'
import { Audit } from '@shared/sections/Audit'
import { LiveMap } from '@shared/sections/LiveMap'
import { Commercial } from '@shared/sections/Commercial'
import { Finance } from '@shared/sections/Finance'
import { Operations } from '@shared/sections/Operations'
import { Settings } from '@shared/sections/Settings'
import { Products } from '@shared/sections/Products'
import { CRM } from '@shared/sections/CRM'

type ModuleInfo = {
  id: string
  label: string
  status: 'implemented' | 'planned'
  description?: string
}

type Tab = 'overview' | 'directory' | 'partners' | 'users' | 'audit' | 'commercial' | 'crm' | 'products' | 'finance' | 'operations' | 'settings' | 'livemap'

export function App() {
  // Rota pública: aceite de convite de usuário (sem login), mesmo padrão de /pay/{token}.
  const inviteToken = /^\/invite\/([^/?#]+)/.exec(window.location.pathname)?.[1] ?? null
  const [authenticated, setAuthenticated] = useState<boolean | null>(null)
  const [user, setUser] = useState<User | null>(null)
  const [scopes, setScopes] = useState<string[]>([])
  const [modules, setModules] = useState<ModuleInfo[]>([])
  const [metrics, setMetrics] = useState<Metrics | null>(null)
  const [tab, setTab] = useState<Tab>('overview')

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
      try {
        const mods = await api<{ modules: ModuleInfo[] }>('/api/v1/platform/modules')
        setModules(mods.modules ?? [])
      } catch {
        setModules([])
      }
      try {
        const m = await api<{ metrics: Metrics }>('/api/v1/backoffice/metrics')
        setMetrics(m.metrics)
      } catch {
        setMetrics(null)
      }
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
      setTab('overview')
    }
  }

  if (inviteToken) {
    return <InviteAccept token={decodeURIComponent(inviteToken)} />
  }
  if (authenticated === null) {
    return <div className="flex min-h-screen items-center justify-center bg-ink-950 text-fg-500">Carregando…</div>
  }
  if (!authenticated) {
    return <Login onSuccess={loadSession} />
  }

  const hasScope = (scope?: string) => !scope || scopes.includes('*') || scopes.includes(scope)

  const groups: NavGroup[] = [
    {
      title: 'Plataforma',
      items: [
        { id: 'overview', label: 'Visão geral', icon: LayoutDashboard },
        { id: 'livemap', label: 'Malha ao vivo', icon: Waypoints },
      ],
    },
    {
      title: 'Diretório & acesso',
      items: [
        { id: 'directory', label: 'Diretório', icon: Contact, hidden: !hasScope('directory:read') },
        { id: 'partners', label: 'Parceiros', icon: Handshake, hidden: !hasScope('partners:read') },
        { id: 'users', label: 'Usuários', icon: UsersIcon, hidden: !hasScope('users:read') },
      ],
    },
    {
      title: 'Comercial',
      items: [
        { id: 'commercial', label: 'Comercial', icon: Briefcase, hidden: !hasScope('commercial:read') },
        { id: 'products', label: 'Produtos', icon: Package, hidden: !hasScope('catalog:read') },
        { id: 'crm', label: 'CRM', icon: KanbanSquare, hidden: !hasScope('commercial:read') },
      ],
    },
    {
      title: 'Financeiro',
      items: [
        { id: 'finance', label: 'Financeiro', icon: Landmark, hidden: !hasScope('payments:read') },
        { id: 'operations', label: 'Operações', icon: Boxes, hidden: !hasScope('assets:read') },
      ],
    },
    {
      title: 'Sistema',
      items: [
        { id: 'settings', label: 'Configurações', icon: SettingsIcon, hidden: !hasScope('settings:read') },
        { id: 'audit', label: 'Auditoria', icon: ScrollText, hidden: !hasScope('audit:read') },
      ],
    },
  ]

  const visibleTabIds = groups.flatMap((g) => g.items.filter((i) => !i.hidden).map((i) => i.id))
  const activeTab = visibleTabIds.includes(tab) ? tab : 'overview'

  return (
    <AppShell
      channel="Backoffice"
      groups={groups}
      active={activeTab}
      onNavigate={(id) => setTab(id as Tab)}
      tenant={user?.providerId ?? undefined}
      userEmail={user?.email ?? ''}
      onLogout={logout}
    >
      {activeTab === 'overview' && (
        <div className="space-y-8">
          <div>
            <h1 className="text-lg font-semibold tracking-tight">Visão geral</h1>
            <p className="mt-1 text-sm text-fg-500">Plataforma unificada de tecnologia financeira.</p>
          </div>
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard label="Módulos ativos" value={modules.filter((m) => m.status === 'implemented').length} />
            <StatCard label="Parceiros" value={metrics?.partners ?? '—'} />
            <StatCard label="Pessoas" value={metrics?.persons ?? '—'} />
            <StatCard label="Propostas" value={metrics?.proposals ?? '—'} />
            <StatCard label="Pagamentos" value={metrics?.payments ?? '—'} />
            <StatCard label="Ativos" value={metrics?.assets ?? '—'} />
            <StatCard label="Eventos de auditoria" value={metrics?.auditEvents ?? '—'} />
            <StatCard label="Escopos" value={scopes.length} />
          </section>
          <StatusWidget />
          <section>
            <h2 className="text-lg font-medium">Módulos da plataforma</h2>
            <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {modules.map((mod) => (
                <ModuleCard key={mod.id} title={mod.label}
                  description={mod.description ?? 'Módulo da plataforma'} status={mod.status} />
              ))}
            </div>
          </section>
        </div>
      )}
      {activeTab === 'directory' && <Directory canWrite={hasScope('directory:write')} />}
      {activeTab === 'partners' && <Partners canWrite={hasScope('partners:write')} />}
      {activeTab === 'users' && <Users canWrite={hasScope('users:write')} />}
      {activeTab === 'commercial' && <Commercial canWrite={hasScope('commercial:write')} canApprove={hasScope('commercial:approve')} />}
      {activeTab === 'products' && <Products canWrite={hasScope('catalog:write')} canWritePlans={hasScope('commercial:write')} />}
      {activeTab === 'crm' && <CRM canWrite={hasScope('commercial:write')} />}
      {activeTab === 'finance' && <Finance canWrite={hasScope('payments:write') || hasScope('wallet:write')} />}
      {activeTab === 'operations' && <Operations canWrite={hasScope('assets:write') || hasScope('notifications:write')} />}
      {activeTab === 'settings' && <Settings canWrite={hasScope('settings:write')} />}
      {activeTab === 'audit' && <Audit />}
      {activeTab === 'livemap' && <LiveMap />}
    </AppShell>
  )
}
