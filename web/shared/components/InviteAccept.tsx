import { useEffect, useState } from 'react'
import { api, ApiError, type PublicInvite } from '@shared/lib/api'
import { roleLabels } from '@shared/lib/roles'

const invalidInviteMessage = 'Este convite é inválido, expirou ou foi revogado.'

const field =
  'mt-1.5 w-full rounded-lg border border-ink-600 bg-ink-950 px-3 py-2.5 text-sm text-fg-100 outline-none transition-colors focus:border-acc-400/70'

// Base do canal onde o convite está sendo aceito ('/' no backoffice,
// '/portal/' no portal, '/app/' no superapp) — o retorno pós-aceite deve
// cair na tela de login do mesmo canal.
const channelBase = /^\/(?:portal|app)\//.exec(window.location.pathname)?.[0] ?? '/'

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
      window.location.assign(`${channelBase}?invite=accepted`)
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
    return <div className="flex min-h-screen items-center justify-center bg-ink-950 text-sm text-fg-500">Carregando…</div>
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-ink-950 px-6 text-fg-100">
      <div className="w-full max-w-sm space-y-5 rounded-2xl border border-ink-700 bg-ink-900 p-8">
        <div>
          <div className="flex items-center gap-2.5">
            <span className="grid size-9 place-items-center rounded-lg bg-acc-400 font-mono text-base font-semibold text-ink-950">
              VY
            </span>
            <div className="leading-tight">
              <p className="text-base font-semibold tracking-tight">TechBan</p>
              <p className="text-xs text-fg-500">Plataforma financeira · sandbox</p>
            </div>
          </div>
          <h1 className="mt-6 text-xl font-semibold tracking-tight">Convite de acesso</h1>
          <p className="mt-1 text-sm text-fg-500">Defina seu nome e senha para ativar a conta.</p>
        </div>
        {invite ? (
          <form onSubmit={submit} className="space-y-5">
            <div className="space-y-1 rounded-lg border border-ink-700 bg-ink-950 px-4 py-3 text-sm">
              <p className="font-medium text-fg-100">{invite.email}</p>
              <p className="text-fg-500">
                {invite.providerName} · {roleLabels[invite.role] ?? invite.role}
              </p>
              <p className="text-xs text-fg-600">
                Válido até {new Date(invite.expiresAt).toLocaleDateString('pt-BR')}
              </p>
            </div>
            <label htmlFor="invite-name" className="block text-sm">
              <span className="text-[13px] text-fg-500">Nome completo</span>
              <input id="invite-name" value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })} required
                className={field} />
            </label>
            <label htmlFor="invite-password" className="block text-sm">
              <span className="text-[13px] text-fg-500">Senha</span>
              <input id="invite-password" type="password" value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })} required minLength={8}
                className={field} />
            </label>
            <label htmlFor="invite-confirm" className="block text-sm">
              <span className="text-[13px] text-fg-500">Confirmar senha</span>
              <input id="invite-confirm" type="password" value={form.confirm}
                onChange={(e) => setForm({ ...form, confirm: e.target.value })} required minLength={8}
                className={field} />
            </label>
            {error && (
              <p role="alert" className="rounded-lg border border-bad-400/30 bg-bad-400/10 px-3 py-2 text-sm text-bad-400">{error}</p>
            )}
            <button type="submit" disabled={submitting}
              className="w-full rounded-lg bg-acc-400 px-4 py-2.5 text-sm font-semibold text-ink-950 transition-colors hover:bg-acc-300 disabled:opacity-50">
              {submitting ? 'Criando conta…' : 'Aceitar convite'}
            </button>
          </form>
        ) : (
          <div className="space-y-4">
            <p role="alert" className="rounded-lg border border-bad-400/30 bg-bad-400/10 px-3 py-2 text-sm text-bad-400">
              {error ?? invalidInviteMessage}
            </p>
            <a href={channelBase} className="block w-full rounded-lg border border-ink-600 px-4 py-2.5 text-center text-sm font-medium text-fg-300 transition-colors hover:bg-ink-850 hover:text-fg-100">
              Ir para o login
            </a>
          </div>
        )}
      </div>
    </div>
  )
}
