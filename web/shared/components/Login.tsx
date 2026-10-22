import { useState } from 'react'
import { api, setToken } from '@shared/lib/api'

const demoProfiles = [
  { label: 'Administrador', email: 'admin@vy.local' },
  { label: 'Operador', email: 'operador@vy.local' },
]
const isDemo = import.meta.env.MODE === 'demo'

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
    <div className="flex min-h-screen items-center justify-center bg-slate-950 px-6">
      <form onSubmit={submit} className="w-full max-w-sm space-y-5 rounded-2xl border border-slate-800 bg-slate-900/60 p-8">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-100">VY TechBan</h1>
          <p className="mt-1 text-sm text-slate-400">Acesso à plataforma</p>
        </div>
        <label className="block text-sm">
          <span className="text-slate-400">Provider</span>
          <input value={provider} onChange={(e) => setProvider(e.target.value)} required
            className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
        </label>
        <label className="block text-sm">
          <span className="text-slate-400">E-mail</span>
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required
            className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
        </label>
        <label className="block text-sm">
          <span className="text-slate-400">Senha</span>
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required
            className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
        </label>
        {mfaRequired && (
          <label className="block text-sm">
            <span className="text-slate-400">Código MFA</span>
            <input value={mfaCode} onChange={(e) => setMfaCode(e.target.value)} required inputMode="numeric" maxLength={6}
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
          </label>
        )}
        {notice && <p className="rounded-lg border border-emerald-800 bg-emerald-950/60 px-3 py-2 text-sm text-emerald-300">{notice}</p>}
        {error && <p className="text-sm text-red-400">{error}</p>}
        <button type="submit" disabled={loading}
          className="w-full rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-emerald-500 disabled:opacity-50">
          {loading ? 'Entrando…' : 'Entrar'}
        </button>
        {isDemo && (
          <div className="border-t border-slate-800 pt-4">
            <p className="text-xs font-medium uppercase tracking-wide text-slate-500">Acesso rápido (demo)</p>
            <div className="mt-2 space-y-2">
              {demoProfiles.map((p) => (
                <button key={p.email} type="button"
                  onClick={() => { setEmail(p.email); setPassword('admin123'); setError(null) }}
                  className="w-full rounded-lg border border-slate-700 px-3 py-2 text-left text-sm text-slate-300 transition hover:border-emerald-600 hover:text-slate-100">
                  <span className="font-medium">{p.label}</span>
                  <span className="block text-xs text-slate-500">{p.email}</span>
                </button>
              ))}
            </div>
            <p className="mt-2 text-xs text-slate-600">Somente ambiente de demonstração.</p>
          </div>
        )}
      </form>
    </div>
  )
}
