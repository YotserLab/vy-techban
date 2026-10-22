import { useCallback, useEffect, useState } from 'react'
import { api, type Proposal, type Representative, type Tariff, type AuthorizedLink } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

export function Commercial({ canWrite, canApprove }: { canWrite: boolean; canApprove: boolean }) {
  const [reps, setReps] = useState<Representative[]>([])
  const [proposals, setProposals] = useState<Proposal[]>([])
  const [tariffs, setTariffs] = useState<Tariff[]>([])
  const [links, setLinks] = useState<AuthorizedLink[]>([])
  const [error, setError] = useState<string | null>(null)
  const [repForm, setRepForm] = useState({ name: '', code: '' })
  const [propForm, setPropForm] = useState({ title: '', amountCents: '' })
  const [tariffForm, setTariffForm] = useState({ name: '', level: 0, percentBps: 0, fixedCents: 0 })
  const [linkForm, setLinkForm] = useState({ scope: 'onboarding', ttlHours: 24 })

  const load = useCallback(async () => {
    try {
      const [r, p, t, l] = await Promise.all([
        api<{ representatives: Representative[] }>('/api/v1/representatives'),
        api<{ proposals: Proposal[] }>('/api/v1/proposals'),
        api<{ tariffs: Tariff[] }>('/api/v1/tariffs'),
        api<{ links: AuthorizedLink[] }>('/api/v1/links'),
      ])
      setReps(r.representatives ?? [])
      setProposals(p.proposals ?? [])
      setTariffs(t.tariffs ?? [])
      setLinks(l.links ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const submit = (url: string, body: unknown, reset: () => void) => async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api(url, { method: 'POST', body: JSON.stringify(body) })
      reset()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao salvar')
    }
  }

  const decide = (id: string, status: string) => async () => {
    try {
      await api(`/api/v1/proposals/${id}/decision`, { method: 'POST', body: JSON.stringify({ status }) })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao decidir')
    }
  }

  const fmtBRL = (cents?: number) =>
    cents == null ? '—' : (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-red-400">{error}</p>}

      <section>
        <h2 className="text-lg font-medium">Representantes</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/representatives', repForm, () => setRepForm({ name: '', code: '' }))}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Nome" value={repForm.name} onChange={(e) => setRepForm({ ...repForm, name: e.target.value })} required />
            <Field label="Código" value={repForm.code} onChange={(e) => setRepForm({ ...repForm, code: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Adicionar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Nome', 'Código', 'Status']}
            rows={reps.map((r) => [r.name, r.code, r.status])} empty="Nenhum representante." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Propostas</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/proposals',
            { title: propForm.title, amountCents: propForm.amountCents ? Number(propForm.amountCents) : undefined },
            () => setPropForm({ title: '', amountCents: '' }))}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Título" value={propForm.title} onChange={(e) => setPropForm({ ...propForm, title: e.target.value })} required />
            <Field label="Valor (centavos)" type="number" value={propForm.amountCents}
              onChange={(e) => setPropForm({ ...propForm, amountCents: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar proposta</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {proposals.map((p) => (
            <div key={p.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{p.title}</span>
                <span className="ml-3 text-slate-400">{fmtBRL(p.amountCents)}</span>
                <span className={`ml-3 rounded px-2 py-0.5 text-xs ${
                  p.status === 'approved' ? 'bg-emerald-900 text-emerald-300' :
                  p.status === 'rejected' ? 'bg-red-900 text-red-300' : 'bg-slate-800 text-slate-300'}`}>
                  {p.status}
                </span>
              </div>
              {canApprove && p.status === 'submitted' && (
                <div className="flex gap-2">
                  <button onClick={decide(p.id, 'approved')}
                    className="rounded bg-emerald-700 px-3 py-1 text-xs text-white hover:bg-emerald-600">Aprovar</button>
                  <button onClick={decide(p.id, 'rejected')}
                    className="rounded bg-red-800 px-3 py-1 text-xs text-white hover:bg-red-700">Rejeitar</button>
                </div>
              )}
            </div>
          ))}
          {proposals.length === 0 && <p className="text-sm text-slate-500">Nenhuma proposta.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Tarifas</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/tariffs',
            { ...tariffForm, level: Number(tariffForm.level), percentBps: Number(tariffForm.percentBps), fixedCents: Number(tariffForm.fixedCents) },
            () => setTariffForm({ name: '', level: 0, percentBps: 0, fixedCents: 0 }))}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Field label="Nome" value={tariffForm.name} onChange={(e) => setTariffForm({ ...tariffForm, name: e.target.value })} required />
            <Field label="Nível" type="number" value={tariffForm.level} onChange={(e) => setTariffForm({ ...tariffForm, level: Number(e.target.value) })} />
            <Field label="Taxa (bps)" type="number" value={tariffForm.percentBps} onChange={(e) => setTariffForm({ ...tariffForm, percentBps: Number(e.target.value) })} />
            <Field label="Fixo (centavos)" type="number" value={tariffForm.fixedCents} onChange={(e) => setTariffForm({ ...tariffForm, fixedCents: Number(e.target.value) })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Nome', 'Nível', 'Taxa', 'Fixo', 'Versão']}
            rows={tariffs.map((t) => [t.name, String(t.level), `${(t.percentBps / 100).toFixed(2)}%`, fmtBRL(t.fixedCents), `v${t.version}`])}
            empty="Nenhuma tarifa." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Links autorizados</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/links', linkForm, () => setLinkForm({ scope: 'onboarding', ttlHours: 24 }))}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Select label="Escopo" value={linkForm.scope} onChange={(e) => setLinkForm({ ...linkForm, scope: e.target.value })}
              options={[
                { value: 'onboarding', label: 'Onboarding' },
                { value: 'document_upload', label: 'Envio de documentos' },
                { value: 'contract_sign', label: 'Assinatura' },
              ]} />
            <Field label="Validade (horas)" type="number" min={1} max={720} value={linkForm.ttlHours}
              onChange={(e) => setLinkForm({ ...linkForm, ttlHours: Number(e.target.value) })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Gerar link</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Escopo', 'Token', 'Expira', 'Status']}
            rows={links.map((l) => [l.scope, l.token.slice(0, 12) + '…', l.expiresAt.slice(0, 10), l.revoked ? 'revogado' : 'ativo'])}
            empty="Nenhum link." />
        </div>
      </section>
    </div>
  )
}
