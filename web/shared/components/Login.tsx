import { useMemo, useState } from 'react'
import { api, setToken } from '@shared/lib/api'

const demoProfiles = [
  { label: 'Administrador', email: 'admin@vy.local' },
  { label: 'Operador', email: 'operador@vy.local' },
]
const isDemo = import.meta.env.MODE === 'demo'

const field =
  'mt-1.5 w-full rounded-lg border border-ink-600 bg-ink-950 px-3 py-2.5 text-sm text-fg-100 placeholder:text-fg-600 outline-none transition-colors focus:border-acc-400/70'

// LedgerStream renders an endless list of ledger postings drifting
// upward — the immutable ledger that sits at the core of the platform.
function LedgerStream() {
  const rows = useMemo(() => {
    const subs = ['wallet.credit', 'charge.capture', 'settle.run', 'link.paid', 'ledger.post', 'vault.token']
    return Array.from({ length: 28 }, (_, i) => {
      const n = (i * 2654435761) % 997
      const cents = 1000 + ((i * 7919) % 900000)
      const dir = i % 3 === 0 ? '-' : '+'
      return {
        id: `${(n * 31 + i).toString(16).padStart(8, '0')}`,
        sub: subs[i % subs.length],
        amt: `${dir} R$ ${(cents / 100).toLocaleString('pt-BR', { minimumFractionDigits: 2 })}`,
        neg: dir === '-',
      }
    })
  }, [])
  const list = [...rows, ...rows]
  return (
    <div className="ledger-stream space-y-2 font-mono text-[11px] leading-relaxed">
      {list.map((r, i) => (
        <div key={i} className="flex items-center justify-between gap-6 text-fg-600">
          <span className="text-fg-500">{r.sub}</span>
          <span>{r.id}</span>
          <span className={r.neg ? 'text-bad-400/70' : 'text-ok-400/70'}>{r.amt}</span>
        </div>
      ))}
    </div>
  )
}

export function Login({ onSuccess }: { onSuccess: () => void }) {
  const [provider, setProvider] = useState('vy')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const [mfaRequired, setMfaRequired] = useState(false)
  const [mfaCode, setMfaCode] = useState('')
  const [notice] = useState(() => {
    const params = new URLSearchParams(window.location.search)
    if (params.get('invite') === 'accepted') {
      window.history.replaceState({}, '', window.location.pathname)
      return 'Convite aceito com sucesso! Entre com seu e-mail e a senha cadastrada.'
    }
    return null
  })

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    setError(null)
    try {
      const res = await api<{ token?: string; mfaRequired?: boolean }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ provider, email, password, mfaCode: mfaCode || undefined }),
      })
      if (res.mfaRequired) {
        setMfaRequired(true)
        setLoading(false)
        return
      }
      setToken(res.token ?? null)
      onSuccess()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Falha ao autenticar')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen bg-ink-950">
      {/* Brand panel — the ledger, always moving. */}
      <aside className="relative hidden w-[42%] overflow-hidden border-r border-ink-700 bg-ink-900 lg:block">
        <div className="absolute inset-0 p-10">
          <LedgerStream />
        </div>
        <div className="absolute inset-x-0 top-0 h-40 bg-gradient-to-b from-ink-900 to-transparent" />
        <div className="absolute inset-x-0 bottom-0 h-40 bg-gradient-to-t from-ink-900 to-transparent" />
        <div className="absolute bottom-0 left-0 p-10">
          <p className="font-mono text-xs text-fg-600">ledger.immutable · outbox → jetstream</p>
          <h2 className="mt-2 max-w-sm text-2xl font-semibold leading-snug tracking-tight text-fg-100">
            Cada centavo registrado, uma única vez.
          </h2>
          <p className="mt-2 max-w-sm text-sm text-fg-500">
            Core financeiro com ledger imutável, liquidação e tokenização — em sandbox.
          </p>
        </div>
      </aside>

      <div className="flex flex-1 items-center justify-center px-6 py-12">
        <form onSubmit={submit} className="w-full max-w-sm">
          <div className="flex items-center gap-2.5">
            <span className="grid size-9 place-items-center rounded-lg bg-acc-400 font-mono text-base font-semibold text-ink-950">
              VY
            </span>
            <div className="leading-tight">
              <p className="text-base font-semibold tracking-tight">TechBan</p>
              <p className="text-xs text-fg-500">Plataforma financeira · sandbox</p>
            </div>
          </div>

          <h1 className="mt-8 text-xl font-semibold tracking-tight">Entrar</h1>
          <p className="mt-1 text-sm text-fg-500">Acesso com as credenciais do seu tenant.</p>

          <div className="mt-6 space-y-4">
            <label className="block text-sm">
              <span className="text-[13px] text-fg-500">Provider</span>
              <input value={provider} onChange={(e) => setProvider(e.target.value)} required className={field} />
            </label>
            <label className="block text-sm">
              <span className="text-[13px] text-fg-500">E-mail</span>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required
                placeholder="voce@empresa.com" className={field} />
            </label>
            <label className="block text-sm">
              <span className="text-[13px] text-fg-500">Senha</span>
              <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required className={field} />
            </label>
            {mfaRequired && (
              <label className="block text-sm">
                <span className="text-[13px] text-fg-500">Código MFA</span>
                <input value={mfaCode} onChange={(e) => setMfaCode(e.target.value)} required inputMode="numeric" maxLength={6}
                  className={field} />
              </label>
            )}
          </div>

          {notice && (
            <p className="mt-4 rounded-lg border border-ok-400/30 bg-ok-400/10 px-3 py-2 text-sm text-ok-400">{notice}</p>
          )}
          {error && (
            <p className="mt-4 rounded-lg border border-bad-400/30 bg-bad-400/10 px-3 py-2 text-sm text-bad-400">{error}</p>
          )}

          <button type="submit" disabled={loading}
            className="mt-6 w-full rounded-lg bg-acc-400 px-4 py-2.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-acc-300 disabled:opacity-50">
            {loading ? 'Entrando…' : 'Entrar'}
          </button>

          {isDemo && (
            <div className="mt-8 border-t border-ink-700 pt-5">
              <p className="text-xs text-fg-600">Acesso rápido (demo)</p>
              <div className="mt-2 space-y-2">
                {demoProfiles.map((p) => (
                  <button key={p.email} type="button"
                    onClick={() => { setEmail(p.email); setPassword('admin123'); setError(null) }}
                    className="w-full rounded-lg border border-ink-600 px-3 py-2 text-left text-sm text-fg-300 transition-colors hover:border-acc-400/50 hover:text-fg-100">
                    <span className="font-medium">{p.label}</span>
                    <span className="block text-xs text-fg-600">{p.email}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
        </form>
      </div>
    </div>
  )
}
