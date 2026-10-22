import { useCallback, useEffect, useState } from 'react'
import { api, type User, type UserInvite } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'
import { SearchField } from '@shared/components/SearchField'
import { useDebouncedValue } from '@shared/lib/useDebouncedValue'
import { roleLabels } from '@shared/lib/roles'

const inviteStatusLabels: Record<string, string> = {
  pending: 'Pendente',
  accepted: 'Aceito',
  revoked: 'Revogado',
  expired: 'Expirado',
}

const inviteStatusStyles: Record<string, string> = {
  pending: 'bg-amber-900 text-amber-300',
  accepted: 'bg-emerald-900 text-emerald-300',
  revoked: 'bg-red-900 text-red-300',
  expired: 'bg-slate-800 text-slate-400',
}

const inviteUrl = (token: string) => `${window.location.origin}/invite/${token}`

export function Users({ canWrite }: { canWrite: boolean }) {
  const [users, setUsers] = useState<User[]>([])
  const [invites, setInvites] = useState<UserInvite[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ email: '', name: '', password: '', role: 'viewer' })
  const [inviteForm, setInviteForm] = useState({ email: '', role: 'viewer' })
  const [lastInvite, setLastInvite] = useState<UserInvite | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [q, setQ] = useState('')
  const debouncedQ = useDebouncedValue(q)

  const load = useCallback(async () => {
    try {
      const qs = debouncedQ ? `?q=${encodeURIComponent(debouncedQ)}` : ''
      const data = await api<{ users: User[] }>(`/api/v1/users${qs}`)
      setUsers(data.users ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [debouncedQ])

  const loadInvites = useCallback(async () => {
    if (!canWrite) return
    try {
      const data = await api<{ invites: UserInvite[] }>('/api/v1/users/invites')
      setInvites(data.invites ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar convites')
    }
  }, [canWrite])

  useEffect(() => { load() }, [load])
  useEffect(() => { loadInvites() }, [loadInvites])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/users', { method: 'POST', body: JSON.stringify(form) })
      setForm({ email: '', name: '', password: '', role: 'viewer' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar')
    }
  }

  const submitInvite = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    try {
      const res = await api<{ invite: UserInvite }>('/api/v1/users/invites', {
        method: 'POST',
        body: JSON.stringify(inviteForm),
      })
      setLastInvite(res.invite)
      setInviteForm({ email: '', role: 'viewer' })
      await loadInvites()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar convite')
    }
  }

  const revokeInvite = async (id: string) => {
    try {
      await api(`/api/v1/invites/${id}/revoke`, { method: 'POST' })
      await loadInvites()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao revogar convite')
    }
  }

  const copyInviteLink = async (invite: UserInvite) => {
    try {
      await navigator.clipboard.writeText(inviteUrl(invite.token))
      setCopiedId(invite.id)
      setTimeout(() => setCopiedId((current) => (current === invite.id ? null : current)), 2000)
    } catch {
      setError('Não foi possível copiar o link do convite')
    }
  }

  const emptyUsers = debouncedQ ? `Nenhum resultado para '${debouncedQ}'` : 'Nenhum usuário.'

  return (
    <div className="space-y-6">
      {canWrite && (
        <form onSubmit={submit} className="grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
          <Field label="Nome" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
          <Field label="E-mail" type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required />
          <Field label="Senha" type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required minLength={8} />
          <Select label="Papel" value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}
            options={[
              { value: 'viewer', label: roleLabels.viewer },
              { value: 'operator', label: roleLabels.operator },
              { value: 'provider_admin', label: roleLabels.provider_admin },
            ]} />
          <div className="flex items-end">
            <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
              Criar usuário
            </button>
          </div>
        </form>
      )}

      {canWrite && (
        <section aria-labelledby="invites-heading" className="space-y-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5">
          <h2 id="invites-heading" className="text-lg font-medium">Convites</h2>
          <form onSubmit={submitInvite} className="grid gap-4 sm:grid-cols-3">
            <Field label="E-mail" type="email" value={inviteForm.email}
              onChange={(e) => setInviteForm({ ...inviteForm, email: e.target.value })} required />
            <Select label="Papel" value={inviteForm.role}
              onChange={(e) => setInviteForm({ ...inviteForm, role: e.target.value })}
              options={[
                { value: 'viewer', label: roleLabels.viewer },
                { value: 'operator', label: roleLabels.operator },
                { value: 'provider_admin', label: roleLabels.provider_admin },
                { value: 'partner_user', label: roleLabels.partner_user },
              ]} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
                Gerar convite
              </button>
            </div>
          </form>
          {lastInvite && (
            <p className="text-sm text-slate-300">
              Link do convite:{' '}
              <code className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-xs break-all">{inviteUrl(lastInvite.token)}</code>
              <button type="button" onClick={() => copyInviteLink(lastInvite)}
                className="ml-2 rounded border border-slate-700 px-2 py-0.5 text-xs text-slate-300 hover:bg-slate-800">
                {copiedId === lastInvite.id ? 'Copiado!' : 'Copiar'}
              </button>
            </p>
          )}
          <div className="space-y-2">
            {invites.map((inv) => (
              <div key={inv.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800 px-4 py-3 text-sm">
                <div>
                  <span className="font-medium">{inv.email}</span>
                  <span className="ml-3 rounded bg-slate-800 px-2 py-0.5 text-xs">{roleLabels[inv.role] ?? inv.role}</span>
                  <span className={`ml-2 rounded px-2 py-0.5 text-xs ${inviteStatusStyles[inv.status] ?? 'bg-slate-800 text-slate-300'}`}>
                    {inviteStatusLabels[inv.status] ?? inv.status}
                  </span>
                  <span className="ml-3 text-xs text-slate-500">
                    expira em {new Date(inv.expiresAt).toLocaleDateString('pt-BR')}
                  </span>
                </div>
                {inv.status === 'pending' && (
                  <div className="flex gap-2">
                    <button type="button" onClick={() => copyInviteLink(inv)}
                      className="rounded border border-slate-700 px-3 py-1 text-xs text-slate-300 hover:bg-slate-800">
                      {copiedId === inv.id ? 'Copiado!' : 'Copiar link'}
                    </button>
                    <button type="button" onClick={() => revokeInvite(inv.id)}
                      className="rounded border border-slate-700 px-3 py-1 text-xs text-slate-300 hover:bg-slate-800">
                      Revogar
                    </button>
                  </div>
                )}
              </div>
            ))}
            {invites.length === 0 && <p className="text-sm text-slate-500">Nenhum convite.</p>}
          </div>
        </section>
      )}

      <SearchField value={q} onChange={setQ} label="Buscar usuários" placeholder="Buscar por nome ou e-mail" />
      {error && <p className="text-sm text-red-400">{error}</p>}
      {canWrite ? (
        <div className="space-y-2">
          {users.map((u) => (
            <div key={u.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{u.name}</span>
                <span className="ml-3 text-slate-400">{u.email}</span>
                <span className="ml-3 rounded bg-slate-800 px-2 py-0.5 text-xs">{roleLabels[u.role] ?? u.role}</span>
                <span className={`ml-2 rounded px-2 py-0.5 text-xs ${u.status === 'active' ? 'bg-emerald-900 text-emerald-300' : 'bg-red-900 text-red-300'}`}>
                  {u.status}
                </span>
              </div>
              <div className="flex gap-2">
                <button onClick={async () => {
                  try {
                    await api(`/api/v1/users/${u.id}/status`, { method: 'POST', body: JSON.stringify({ status: u.status === 'active' ? 'blocked' : 'active' }) })
                    await load()
                  } catch (err) { setError(err instanceof Error ? err.message : 'Erro') }
                }} className="rounded border border-slate-700 px-3 py-1 text-xs text-slate-300 hover:bg-slate-800">
                  {u.status === 'active' ? 'Bloquear' : 'Desbloquear'}
                </button>
                <button onClick={async () => {
                  try {
                    await api(`/api/v1/users/${u.id}/sessions/revoke`, { method: 'POST' })
                  } catch (err) { setError(err instanceof Error ? err.message : 'Erro') }
                }} className="rounded border border-slate-700 px-3 py-1 text-xs text-slate-300 hover:bg-slate-800">
                  Revogar sessões
                </button>
              </div>
            </div>
          ))}
          {users.length === 0 && <p className="text-sm text-slate-500">{emptyUsers}</p>}
        </div>
      ) : (
        <DataTable
          headers={['Nome', 'E-mail', 'Papel', 'Status']}
          rows={users.map((u) => [u.name, u.email, roleLabels[u.role] ?? u.role, u.status])}
          empty={emptyUsers}
        />
      )}
    </div>
  )
}
