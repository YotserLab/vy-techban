import { Smartphone } from 'lucide-react'
import { SessionGate } from '@shared/components/SessionGate'
import { AppShell } from '@shared/components/AppShell'
import { Superapp } from '@shared/sections/Superapp'

export function App() {
  return (
    <SessionGate>
      {({ user, logout, hasScope }) => (
        <AppShell
          channel="Superapp"
          groups={[{ items: [{ id: 'superapp', label: 'Conta', icon: Smartphone }] }]}
          active="superapp"
          onNavigate={() => {}}
          tenant={user.providerId}
          userEmail={user.email}
          onLogout={logout}
        >
          <Superapp canWrite={hasScope('wallet:write') || hasScope('support:write')} />
        </AppShell>
      )}
    </SessionGate>
  )
}
