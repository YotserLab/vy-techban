import type { ReactNode } from 'react'
import { LogOut } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { useBrand } from './BrandProvider'
import { NotificationBell } from './NotificationBell'

export type NavItem = {
  id: string
  label: string
  icon: LucideIcon
  hidden?: boolean
}

export type NavGroup = {
  title?: string
  items: NavItem[]
}

// AppShell is the ops-console chrome shared by the channel apps:
// a fixed nav rail on the left, a slim topbar carrying tenant/user
// context, and the routed content area.
export function AppShell({
  channel,
  groups,
  active,
  onNavigate,
  tenant,
  userEmail,
  onLogout,
  children,
}: {
  channel: string
  groups: NavGroup[]
  active: string
  onNavigate: (id: string) => void
  tenant?: string
  userEmail: string
  onLogout: () => void
  children: ReactNode
}) {
  const brand = useBrand()
  return (
    <div className="flex min-h-screen bg-ink-950 text-fg-100">
      <aside className="fixed inset-y-0 left-0 z-30 flex w-60 flex-col border-r border-ink-700 bg-ink-900">
        <div className="flex h-14 items-center gap-2.5 border-b border-ink-700 px-5">
          {brand.logoUrl ? (
            <img
              src={brand.logoUrl}
              alt={brand.name ?? ''}
              className="h-8 w-auto max-w-24 object-contain"
            />
          ) : (
            <span className="grid size-7 place-items-center rounded-md bg-acc-400 font-mono text-sm font-semibold text-ink-950">
              VY
            </span>
          )}
          <div className="leading-tight">
            <p className="text-sm font-semibold tracking-tight">TechBan</p>
            <p className="text-[11px] text-fg-500">{channel}</p>
          </div>
        </div>
        <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
          {groups.map((g, gi) => (
            <div key={gi}>
              {g.title && (
                <p className="mb-1.5 px-2.5 font-mono text-[10px] font-medium tracking-[0.14em] text-fg-600">
                  {g.title}
                </p>
              )}
              <ul className="space-y-0.5">
                {g.items.filter((i) => !i.hidden).map((item) => {
                  const isActive = item.id === active
                  const Icon = item.icon
                  return (
                    <li key={item.id}>
                      <button
                        onClick={() => onNavigate(item.id)}
                        className={`relative flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm transition-colors ${
                          isActive
                            ? 'bg-ink-800 font-medium text-fg-100'
                            : 'text-fg-500 hover:bg-ink-850 hover:text-fg-300'
                        }`}
                      >
                        {isActive && (
                          <span className="absolute left-0 top-1/2 h-4 w-0.5 -translate-y-1/2 rounded-full bg-acc-400" />
                        )}
                        <Icon size={16} strokeWidth={1.75} className={isActive ? 'text-acc-400' : undefined} />
                        {item.label}
                      </button>
                    </li>
                  )
                })}
              </ul>
            </div>
          ))}
        </nav>
        <div className="border-t border-ink-700 px-5 py-3 font-mono text-[10px] text-fg-600">
          {brand.tagline && <p className="mb-1 text-fg-500">{brand.tagline}</p>}
          vy-techban-ms · sandbox
        </div>
      </aside>

      <div className="ml-60 flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-ink-700 bg-ink-950/80 px-6 backdrop-blur">
          <div className="flex items-center gap-3">
            {(brand.name || tenant) && (
              <span className="rounded-md border border-ink-600 bg-ink-850 px-2 py-1 font-mono text-xs text-fg-300">
                {brand.name ?? tenant}
              </span>
            )}
          </div>
          <div className="flex items-center gap-4">
            <NotificationBell tenant={tenant} userEmail={userEmail} />
            <span className="text-sm text-fg-500">{userEmail}</span>
            <button
              onClick={onLogout}
              className="flex items-center gap-1.5 rounded-lg border border-ink-600 px-2.5 py-1.5 text-sm text-fg-300 transition-colors hover:border-ink-700 hover:bg-ink-850 hover:text-fg-100"
            >
              <LogOut size={14} strokeWidth={1.75} />
              Sair
            </button>
          </div>
        </header>
        <main className="min-w-0 flex-1 px-6 py-6">{children}</main>
      </div>
    </div>
  )
}
