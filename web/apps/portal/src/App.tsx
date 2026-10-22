import { useState } from 'react'
import {
  LayoutDashboard,
  CalendarClock,
  Landmark,
  Scale,
  Link2,
  ShoppingCart,
} from 'lucide-react'
import { SessionGate } from '@shared/components/SessionGate'
import { AppShell, type NavGroup } from '@shared/components/AppShell'
import { BrandProvider } from '@shared/components/BrandProvider'
import { Portal, type PortalView } from '@shared/sections/Portal'

const groups: NavGroup[] = [
  {
    title: 'Parceiro',
    items: [{ id: 'overview', label: 'Visão geral', icon: LayoutDashboard }],
  },
  {
    title: 'Financeiro',
    items: [
      { id: 'receivables', label: 'Recebíveis', icon: CalendarClock },
      { id: 'settlements', label: 'Liquidações', icon: Landmark },
      { id: 'reconciliation', label: 'Reconciliação', icon: Scale },
    ],
  },
  {
    title: 'Vendas',
    items: [
      { id: 'links', label: 'Links de pagamento', icon: Link2 },
      { id: 'sales', label: 'Vendas', icon: ShoppingCart },
    ],
  },
]

export function App() {
  const [view, setView] = useState<PortalView>('overview')

  return (
    <SessionGate>
      {({ user, logout, hasScope }) => (
        <BrandProvider>
          <AppShell
            channel="Portal do parceiro"
            groups={groups}
            active={view}
            onNavigate={(id) => setView(id as PortalView)}
            tenant={user.providerId}
            userEmail={user.email}
            onLogout={logout}
          >
            <Portal canApprove={hasScope('commercial:approve')} view={view} onNavigate={setView} />
          </AppShell>
        </BrandProvider>
      )}
    </SessionGate>
  )
}
