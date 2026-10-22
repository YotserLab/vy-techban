import { useState } from 'react'
import { CalendarClock, Home, Package, ReceiptText, Send, Star } from 'lucide-react'
import { SessionGate } from '@shared/components/SessionGate'
import { AppShell } from '@shared/components/AppShell'
import { BrandProvider } from '@shared/components/BrandProvider'
import { Superapp, type SuperappView } from '@shared/sections/Superapp'

const WRITE_SCOPES = [
  'wallet:write',
  'payments:write',
  'points:write',
  'catalog:write',
  'commercial:write',
]

export function App() {
  const [view, setView] = useState<SuperappView>('home')
  return (
    <SessionGate>
      {({ user, logout, hasScope }) => (
        <BrandProvider>
          <AppShell
            channel="Superapp"
            groups={[
              {
                title: 'CONTA',
                items: [
                  { id: 'home', label: 'Início', icon: Home },
                  { id: 'extrato', label: 'Extrato', icon: ReceiptText },
                ],
              },
              {
                title: 'PAGAMENTOS',
                items: [
                  { id: 'pagar', label: 'Pagar', icon: Send },
                  { id: 'agenda', label: 'Agenda', icon: CalendarClock },
                ],
              },
              {
                title: 'BENEFÍCIOS',
                items: [
                  { id: 'pontos', label: 'Pontos', icon: Star },
                  { id: 'produtos', label: 'Produtos', icon: Package },
                ],
              },
            ]}
            active={view}
            onNavigate={(id) => setView(id as SuperappView)}
            tenant={user.providerId}
            userEmail={user.email}
            onLogout={logout}
          >
            <Superapp
              view={view}
              onNavigate={setView}
              userName={user.name}
              canWrite={WRITE_SCOPES.some((s) => hasScope(s))}
            />
          </AppShell>
        </BrandProvider>
      )}
    </SessionGate>
  )
}
