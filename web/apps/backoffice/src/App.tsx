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
  Palette,
} from 'lucide-react'
import {
  api,
  getToken,
  setToken,
  type Asset,
  type Partner,
  type Payment,
  type PaymentLink,
  type Person,
  type Proposal,
  type Receivable,
  type User,
} from '@shared/lib/api'
import { Login } from '@shared/components/Login'
import { InviteAccept } from '@shared/components/InviteAccept'
import { AppShell, type NavGroup } from '@shared/components/AppShell'
import { BrandProvider } from '@shared/components/BrandProvider'
import { StatCard } from '@shared/components/StatCard'
import { ModuleCard } from '@shared/components/ModuleCard'
import { StatusWidget } from '@shared/components/StatusWidget'
import { ExecutiveHero } from '@shared/components/ExecutiveHero'
import { Directory } from '@shared/sections/Directory'
import { Partners } from '@shared/sections/Partners'
import { Users } from '@shared/sections/Users'
import { Audit, type AuditEvent } from '@shared/sections/Audit'
import { LiveMap } from '@shared/sections/LiveMap'
import { Commercial } from '@shared/sections/Commercial'
import { Finance } from '@shared/sections/Finance'
import { Operations } from '@shared/sections/Operations'
import { Settings } from '@shared/sections/Settings'
import { Products } from '@shared/sections/Products'
import { CRM } from '@shared/sections/CRM'
import { Branding } from '@shared/sections/Branding'

type ModuleInfo = {
  id: string
  label: string
  status: 'implemented' | 'planned'
  description?: string
}

type Tab = 'overview' | 'directory' | 'partners' | 'users' | 'audit' | 'commercial' | 'crm' | 'products' | 'finance' | 'operations' | 'settings' | 'branding' | 'livemap'

// Visão geral: não existe /api/v1/backoffice/metrics — cada card conta
// registros via endpoint real de lista. Falhas individuais (404, 403 por
// falta de escopo) deixam o card em '—' sem derrubar os demais.
type OverviewStats = Partial<{
  partners: number
  persons: number
  proposals: number
  payments: number
  assets: number
  auditEvents: number
  openReceivables: number
  activeLinks: number
}>

type StatLoader = { key: keyof OverviewStats; load: () => Promise<number> }

// Recebíveis "em aberto": qualquer estágio anterior à liquidação
// (o saga do settlement usa scheduled → settling → settled).
const OPEN_RECEIVABLE_STATUSES = new Set(['pending', 'scheduled', 'settling', 'available'])

const STAT_LOADERS: StatLoader[] = [
  { key: 'partners', load: async () => (await api<{ partners: Partner[] }>('/api/v1/partners')).partners?.length ?? 0 },
  { key: 'persons', load: async () => (await api<{ persons: Person[] }>('/api/v1/persons')).persons?.length ?? 0 },
  { key: 'proposals', load: async () => (await api<{ proposals: Proposal[] }>('/api/v1/proposals')).proposals?.length ?? 0 },
  { key: 'payments', load: async () => (await api<{ payments: Payment[] }>('/api/v1/payments')).payments?.length ?? 0 },
  { key: 'assets', load: async () => (await api<{ assets: Asset[] }>('/api/v1/assets')).assets?.length ?? 0 },
  { key: 'auditEvents', load: async () => (await api<{ events: AuditEvent[] }>('/api/v1/audit/events?limit=500')).events?.length ?? 0 },
  {
    key: 'openReceivables',
    load: async () => (await api<{ receivables: Receivable[] }>('/api/v1/receivables'))
      .receivables?.filter((r) => OPEN_RECEIVABLE_STATUSES.has(r.status)).length ?? 0,
  },
  {
    key: 'activeLinks',
    load: async () => (await api<{ links: PaymentLink[] }>('/api/v1/payment-links'))
      .links?.filter((l) => l.active).length ?? 0,
  },
]

export function App() {
  // Rota pública: aceite de convite de usuário (sem login), mesmo padrão de /pay/{token}.
  const inviteToken = /^\/invite\/([^/?#]+)/.exec(window.location.pathname)?.[1] ?? null
  const [authenticated, setAuthenticated] = useState<boolean | null>(null)
  const [user, setUser] = useState<User | null>(null)
  const [scopes, setScopes] = useState<string[]>([])
  const [modules, setModules] = useState<ModuleInfo[]>([])
  const [stats, setStats] = useState<OverviewStats>({})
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
      const results = await Promise.allSettled(STAT_LOADERS.map((s) => s.load()))
      setStats(Object.fromEntries(
        STAT_LOADERS.flatMap((s, i) => {
          const r = results[i]
          return r.status === 'fulfilled' ? [[s.key, r.value]] : []
        }),
      ))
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
        { id: 'branding', label: 'Marca & Domínio', icon: Palette, hidden: !hasScope('settings:read') },
        { id: 'settings', label: 'Configurações', icon: SettingsIcon, hidden: !hasScope('settings:read') },
        { id: 'audit', label: 'Auditoria', icon: ScrollText, hidden: !hasScope('audit:read') },
      ],
    },
  ]

  const visibleTabIds = groups.flatMap((g) => g.items.filter((i) => !i.hidden).map((i) => i.id))
  const activeTab = visibleTabIds.includes(tab) ? tab : 'overview'

  return (
    <BrandProvider>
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
          <ExecutiveHero onNavigateTab={(t) => setTab(t as Tab)} />
          <StatusWidget />
          <section>
            <h2 className="text-lg font-medium text-white">Métricas de inventário &amp; sistema</h2>
            <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
              <StatCard label="Módulos ativos" value={modules.filter((m) => m.status === 'implemented').length} />
              <StatCard label="Parceiros" value={stats.partners ?? '—'} />
              <StatCard label="Pessoas" value={stats.persons ?? '—'} />
              <StatCard label="Propostas" value={stats.proposals ?? '—'} />
              <StatCard label="Pagamentos" value={stats.payments ?? '—'} />
              <StatCard label="Ativos" value={stats.assets ?? '—'} />
              <StatCard label="Eventos de auditoria" value={stats.auditEvents ?? '—'} />
              <StatCard label="Recebíveis em aberto" value={stats.openReceivables ?? '—'} />
              <StatCard label="Links ativos" value={stats.activeLinks ?? '—'} />
              <StatCard label="Escopos" value={scopes.length} />
            </div>
          </section>
          <section>
            <h2 className="text-lg font-medium text-white">Módulos da plataforma</h2>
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
      {activeTab === 'crm' && <CRM canWrite={hasScope('commercial:write')} canApprove={hasScope('commercial:approve')} />}
      {activeTab === 'finance' && <Finance canWrite={hasScope('payments:write') || hasScope('wallet:write')} />}
      {activeTab === 'operations' && <Operations canWrite={hasScope('assets:write') || hasScope('notifications:write')} />}
      {activeTab === 'settings' && <Settings canWrite={hasScope('settings:write')} />}
      {activeTab === 'branding' && <Branding canWrite={hasScope('settings:write')} />}
      {activeTab === 'audit' && <Audit />}
      {activeTab === 'livemap' && <LiveMap />}
    </AppShell>
    </BrandProvider>
  )
}
