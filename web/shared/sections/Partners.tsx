import { useCallback, useEffect, useState } from 'react'
import { api, type Partner } from '@shared/lib/api'
import { Field } from '@shared/components/Field'
import { SearchField } from '@shared/components/SearchField'
import { useDebouncedValue } from '@shared/lib/useDebouncedValue'

const nextPartnerStatus: Record<string, string> = {
  active: 'suspended',
  suspended: 'offboarded',
  offboarded: 'active',
}

export function Partners({ canWrite }: { canWrite: boolean }) {
  const [partners, setPartners] = useState<Partner[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ slug: '', name: '' })
  const [q, setQ] = useState('')
  const debouncedQ = useDebouncedValue(q)

  const load = useCallback(async () => {
    try {
      // provider-service não filtra por q — a busca é client-side.
      const data = await api<{ partners: Partner[] }>('/api/v1/partners')
      setPartners(data.partners ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const qLower = debouncedQ.toLowerCase()
  const filtered = qLower
    ? partners.filter((p) => p.name.toLowerCase().includes(qLower) || p.slug.toLowerCase().includes(qLower))
    : partners

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/partners', { method: 'POST', body: JSON.stringify(form) })
      setForm({ slug: '', name: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar')
    }
  }

  const cycleStatus = (partner: Partner) => async () => {
    const status = nextPartnerStatus[partner.status] ?? 'active'
    try {
      await api(`/api/v1/partners/${partner.id}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao atualizar status')
    }
  }

  return (
    <div className="space-y-6">
      {canWrite && (
        <form onSubmit={submit} className="grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-3">
          <Field label="Slug" value={form.slug} onChange={(e) => setForm({ ...form, slug: e.target.value })} required />
          <Field label="Nome" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
          <div className="flex items-end">
            <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
              Cadastrar
            </button>
          </div>
        </form>
      )}
      <SearchField value={q} onChange={setQ} label="Buscar parceiros" placeholder="Buscar por nome ou slug" />
      {error && <p className="text-sm text-bad-400">{error}</p>}
      <div className="space-y-2">
        {filtered.map((p) => (
          <div key={p.id} className="flex items-center justify-between rounded-lg border border-ink-700 px-4 py-3 text-sm">
            <div>
              <span className="font-medium">{p.name}</span>
              <span className="ml-3 font-mono text-xs text-fg-600">{p.slug}</span>
              <span className="ml-3 rounded bg-ink-800 px-2 py-0.5 text-xs">{p.status}</span>
              <span className="ml-3 text-xs text-fg-600">{new Date(p.createdAt).toLocaleDateString('pt-BR')}</span>
            </div>
            {canWrite && (
              <button onClick={cycleStatus(p)}
                className="rounded border border-ink-600 px-2 py-1 text-xs text-fg-500 hover:bg-ink-800">
                → {nextPartnerStatus[p.status] ?? 'active'}
              </button>
            )}
          </div>
        ))}
        {filtered.length === 0 && (
          <p className="text-sm text-fg-600">
            {debouncedQ ? `Nenhum resultado para '${debouncedQ}'` : 'Nenhum partner neste provider.'}
          </p>
        )}
      </div>
    </div>
  )
}
