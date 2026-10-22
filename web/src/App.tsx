import { useCallback, useEffect, useState } from 'react'
import { api, getToken, setToken, type Metrics, type User } from './lib/api'
import { Login } from './components/Login'
import { InviteAccept } from './components/InviteAccept'
import { StatCard } from './components/StatCard'
import { ModuleCard } from './components/ModuleCard'
import { StatusBadge } from './components/StatusBadge'
import { StatusWidget } from './components/StatusWidget'
import { Directory } from './sections/Directory'
import { Partners } from './sections/Partners'
import { Users } from './sections/Users'
import { Audit } from './sections/Audit'
import { LiveMap } from './sections/LiveMap'
import { Commercial } from './sections/Commercial'
import { Finance } from './sections/Finance'
import { Operations } from './sections/Operations'
import { Settings } from './sections/Settings'
import { Portal } from './sections/Portal'
import { Superapp } from './sections/Superapp'
import { Products } from './sections/Products'
import { CRM } from './sections/CRM'

type ModuleInfo = {
  id: string
  label: string
  status: 'implemented' | 'planned'
  description?: string
}

type Tab = 'overview' | 'directory' | 'partners' | 'users' | 'audit' | 'commercial' | 'crm' | 'products' | 'finance' | 'operations' | 'settings' | 'portal' | 'superapp' | 'livemap'

const tabs: { id: Tab; label: string; scope?: string }[] = [
  { id: 'overview', label: 'Visão geral' },
  { id: 'livemap', label: 'Malha ao vivo' },
  { id: 'directory', label: 'Diretório', scope: 'directory:read' },
  { id: 'partners', label: 'Parceiros', scope: 'partners:read' },
  { id: 'users', label: 'Usuários', scope: 'users:read' },
  { id: 'commercial', label: 'Comercial', scope: 'commercial:read' },
  { id: 'products', label: 'Produtos', scope: 'catalog:read' },
  { id: 'crm', label: 'CRM', scope: 'commercial:read' },
  { id: 'finance', label: 'Financeiro', scope: 'payments:read' },
  { id: 'operations', label: 'Operações', scope: 'assets:read' },
  { id: 'settings', label: 'Configurações', scope: 'settings:read' },
  { id: 'portal', label: 'Portal', scope: 'portal:read' },
  { id: 'superapp', label: 'Superapp', scope: 'catalog:read' },
  { id: 'audit', label: 'Auditoria', scope: 'audit:read' },
]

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
    return <div className="flex min-h-screen items-center justify-center bg-slate-950 text-slate-400">Carregando…</div>
  }
  if (!authenticated) {
    return <Login onSuccess={loadSession} />
  }

  const hasScope = (scope?: string) => !scope || scopes.includes('*') || scopes.includes(scope)
  const visibleTabs = tabs.filter((t) => hasScope(t.scope))
  const activeTab = visibleTabs.some((t) => t.id === tab) ? tab : 'overview'

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <div className="mx-auto max-w-7xl px-6 py-8">
        <header className="flex flex-wrap items-center justify-between gap-4 border-b border-slate-800 pb-6">
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">VY TechBan</h1>
            <p className="mt-1 text-sm text-slate-400">
              Plataforma unificada de tecnologia financeira — fundação TechBan
            </p>
          </div>
          <div className="flex items-center gap-3">
            <StatusBadge status="operational" />
            <span className="text-sm text-slate-400">{user?.name} · {user?.role}</span>
            <button onClick={logout}
              className="rounded-lg border border-slate-700 px-3 py-1.5 text-sm text-slate-300 hover:bg-slate-800">
              Sair
            </button>
          </div>
        </header>

        <nav className="mt-6 flex gap-2 border-b border-slate-800">
          {visibleTabs.map((t) => (
            <button key={t.id} onClick={() => setTab(t.id)}
              className={`px-4 py-2 text-sm font-medium transition ${
                activeTab === t.id
                  ? 'border-b-2 border-emerald-500 text-emerald-400'
                  : 'text-slate-400 hover:text-slate-200'
              }`}>
              {t.label}
            </button>
          ))}
        </nav>

        <main className="mt-8">
          {activeTab === 'overview' && (
            <div className="space-y-8">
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
          {activeTab === 'portal' && <Portal canApprove={hasScope('commercial:approve')} />}
          {activeTab === 'superapp' && <Superapp canWrite={hasScope('wallet:write') || hasScope('support:write')} />}
          {activeTab === 'audit' && <Audit />}
          {activeTab === 'livemap' && <LiveMap />}
        </main>
      </div>
    </div>
  )
}
