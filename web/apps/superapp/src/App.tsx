import { SessionGate } from '@shared/components/SessionGate'
import { Superapp } from '@shared/sections/Superapp'

export function App() {
  return (
    <SessionGate>
      {({ user, logout, hasScope }) => (
        <div className="min-h-screen bg-slate-950 text-slate-100">
          <header className="border-b border-slate-800 bg-slate-900/60 px-6 py-4 backdrop-blur">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4">
              <div>
                <p className="text-xs uppercase tracking-[0.3em] text-cyan-400">VY TechBan</p>
                <h1 className="text-xl font-semibold">Superapp</h1>
              </div>
              <div className="flex items-center gap-4 text-sm text-slate-400">
                <span>{user.email}</span>
                <button onClick={logout} className="rounded-lg border border-slate-700 px-3 py-1.5 text-slate-300 transition hover:border-slate-500 hover:text-white">
                  Sair
                </button>
              </div>
            </div>
          </header>
          <main className="mx-auto max-w-6xl px-6 py-8">
            <Superapp canWrite={hasScope('wallet:write') || hasScope('support:write')} />
          </main>
        </div>
      )}
    </SessionGate>
  )
}
