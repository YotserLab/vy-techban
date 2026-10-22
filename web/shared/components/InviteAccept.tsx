import { useEffect, useState } from 'react'
import { api, ApiError, type PublicInvite } from '@shared/lib/api'
import { roleLabels } from '@shared/lib/roles'

const invalidInviteMessage = 'Este convite é inválido, expirou ou foi revogado.'

export function InviteAccept({ token }: { token: string }) {
  const [invite, setInvite] = useState<PublicInvite | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [form, setForm] = useState({ name: '', password: '', confirm: '' })

  useEffect(() => {
    let cancelled = false
    api<{ invite: PublicInvite }>(`/api/v1/invites/${encodeURIComponent(token)}/resolve`)
      .then((data) => { if (!cancelled) setInvite(data.invite) })
      .catch((err) => {
        if (cancelled) return
        if (err instanceof ApiError && (err.status === 400 || err.status === 404 || err.status === 410)) {
          setError(invalidInviteMessage)
        } else {
          setError(err instanceof Error ? err.message : 'Erro ao carregar convite')
        }
      })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [token])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (form.password !== form.confirm) {
      setError('As senhas não conferem.')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      await api('/api/v1/invites/accept', {
        method: 'POST',
        body: JSON.stringify({ token, name: form.name, password: form.password }),
      })
      window.location.assign('/?invite=accepted')
    } catch (err) {
      if (err instanceof ApiError && (err.status === 400 || err.status === 404 || err.status === 410)) {
        setError(invalidInviteMessage)
      } else {
        setError(err instanceof Error ? err.message : 'Erro ao aceitar convite')
      }
      setSubmitting(false)
    }
  }

  if (loading) {
    return <div className="flex min-h-screen items-center justify-center bg-slate-950 text-slate-400">Carregando…</div>
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-950 px-6">
      <div className="w-full max-w-sm space-y-5 rounded-2xl border border-slate-800 bg-slate-900/60 p-8">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-100">VY TechBan</h1>
          <p className="mt-1 text-sm text-slate-400">Convite de acesso</p>
        </div>
        {invite ? (
          <form onSubmit={submit} className="space-y-5">
            <div className="space-y-1 rounded-lg border border-slate-800 bg-slate-950/60 px-4 py-3 text-sm">
              <p className="text-slate-300">{invite.email}</p>
              <p className="text-slate-400">
                {invite.providerName} · {roleLabels[invite.role] ?? invite.role}
              </p>
              <p className="text-xs text-slate-500">
                Válido até {new Date(invite.expiresAt).toLocaleDateString('pt-BR')}
              </p>
            </div>
            <div>
              <label htmlFor="invite-name" className="block text-sm text-slate-400">Nome completo</label>
              <input id="invite-name" value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })} required
                className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
            </div>
            <div>
              <label htmlFor="invite-password" className="block text-sm text-slate-400">Senha</label>
              <input id="invite-password" type="password" value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })} required minLength={8}
                className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
            </div>
            <div>
              <label htmlFor="invite-confirm" className="block text-sm text-slate-400">Confirmar senha</label>
              <input id="invite-confirm" type="password" value={form.confirm}
                onChange={(e) => setForm({ ...form, confirm: e.target.value })} required minLength={8}
                className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none focus:border-emerald-600" />
            </div>
            {error && <p role="alert" className="text-sm text-red-400">{error}</p>}
            <button type="submit" disabled={submitting}
              className="w-full rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-emerald-500 disabled:opacity-50">
              {submitting ? 'Criando conta…' : 'Aceitar convite'}
            </button>
          </form>
        ) : (
          <div className="space-y-4">
            <p role="alert" className="text-sm text-red-400">{error ?? invalidInviteMessage}</p>
            <a href="/" className="block w-full rounded-lg border border-slate-700 px-4 py-2 text-center text-sm font-medium text-slate-300 transition hover:bg-slate-800">
              Ir para o login
            </a>
          </div>
        )}
      </div>
    </div>
  )
}
