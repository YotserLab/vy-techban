import { Wallet } from 'lucide-react'
import { SessionGate } from '@shared/components/SessionGate'
import { AppShell } from '@shared/components/AppShell'
import { Portal } from '@shared/sections/Portal'

export function App() {
  return (
    <SessionGate>
      {({ user, logout, hasScope }) => (
        <AppShell
          channel="Portal do parceiro"
          groups={[{ items: [{ id: 'portal', label: 'Carteira', icon: Wallet }] }]}
          active="portal"
          onNavigate={() => {}}
          tenant={user.providerId}
          userEmail={user.email}
          onLogout={logout}
        >
          <Portal canApprove={hasScope('commercial:approve')} />
        </AppShell>
      )}
    </SessionGate>
  )
}
