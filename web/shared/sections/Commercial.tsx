import { useCallback, useEffect, useState } from 'react'
import { api, type Proposal, type Representative, type Tariff, type PaymentLink } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

export function Commercial({ canWrite, canApprove }: { canWrite: boolean; canApprove: boolean }) {
  const [reps, setReps] = useState<Representative[]>([])
  const [proposals, setProposals] = useState<Proposal[]>([])
  const [tariffs, setTariffs] = useState<Tariff[]>([])
  const [links, setLinks] = useState<PaymentLink[]>([])
  const [error, setError] = useState<string | null>(null)
  const [repForm, setRepForm] = useState({ name: '', code: '' })
  const [propForm, setPropForm] = useState({ title: '', amountCents: '' })
  const [tariffForm, setTariffForm] = useState({ name: '', level: 0, percentBps: 0, fixedCents: 0 })
  const [linkForm, setLinkForm] = useState({ kind: 'static', amountCents: '', description: '', maxUses: '', expiresAt: '' })
  const [copiedId, setCopiedId] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      const [r, p, t, l] = await Promise.all([
        api<{ representatives: Representative[] }>('/api/v1/representatives'),
        api<{ proposals: Proposal[] }>('/api/v1/proposals'),
        api<{ tariffs: Tariff[] }>('/api/v1/tariffs'),
        api<{ links: PaymentLink[] }>('/api/v1/payment-links'),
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

  const revokeLink = (id: string) => async () => {
    try {
      await api(`/api/v1/payment-links/${id}/revoke`, { method: 'POST' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao revogar link')
    }
  }

  const payUrl = (token: string) => `${window.location.origin}/api/v1/pay/${token}`

  const copyPayLink = async (link: PaymentLink) => {
    try {
      await navigator.clipboard.writeText(payUrl(link.token))
      setCopiedId(link.id)
      setTimeout(() => setCopiedId((current) => (current === link.id ? null : current)), 2000)
    } catch {
      setError('Não foi possível copiar a URL do link')
    }
  }

  const fmtBRL = (cents?: number) =>
    cents == null ? '—' : (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-bad-400">{error}</p>}

      <section>
        <h2 className="text-lg font-medium">Representantes</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/representatives', repForm, () => setRepForm({ name: '', code: '' }))}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-3">
            <Field label="Nome" value={repForm.name} onChange={(e) => setRepForm({ ...repForm, name: e.target.value })} required />
            <Field label="Código" value={repForm.code} onChange={(e) => setRepForm({ ...repForm, code: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Adicionar</button>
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
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-3">
            <Field label="Título" value={propForm.title} onChange={(e) => setPropForm({ ...propForm, title: e.target.value })} required />
            <Field label="Valor (centavos)" type="number" value={propForm.amountCents}
              onChange={(e) => setPropForm({ ...propForm, amountCents: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Criar proposta</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {proposals.map((p) => (
            <div key={p.id} className="flex items-center justify-between rounded-lg border border-ink-700 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{p.title}</span>
                <span className="ml-3 text-fg-500">{fmtBRL(p.amountCents)}</span>
                <span className={`ml-3 rounded px-2 py-0.5 text-xs ${
                  p.status === 'approved' ? 'bg-ok-400/10 text-ok-400' :
                  p.status === 'rejected' ? 'bg-bad-400/10 text-bad-400' : 'bg-ink-800 text-fg-300'}`}>
                  {p.status}
                </span>
              </div>
              {canApprove && p.status === 'submitted' && (
                <div className="flex gap-2">
                  <button onClick={decide(p.id, 'approved')}
                    className="rounded bg-acc-500 px-3 py-1 text-xs text-ink-950 hover:bg-acc-400">Aprovar</button>
                  <button onClick={decide(p.id, 'rejected')}
                    className="rounded bg-bad-400/30 px-3 py-1 text-xs text-fg-100 hover:bg-bad-400/40">Rejeitar</button>
                </div>
              )}
            </div>
          ))}
          {proposals.length === 0 && <p className="text-sm text-fg-600">Nenhuma proposta.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Tarifas</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/tariffs',
            { ...tariffForm, level: Number(tariffForm.level), percentBps: Number(tariffForm.percentBps), fixedCents: Number(tariffForm.fixedCents) },
            () => setTariffForm({ name: '', level: 0, percentBps: 0, fixedCents: 0 }))}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Field label="Nome" value={tariffForm.name} onChange={(e) => setTariffForm({ ...tariffForm, name: e.target.value })} required />
            <Field label="Nível" type="number" value={tariffForm.level} onChange={(e) => setTariffForm({ ...tariffForm, level: Number(e.target.value) })} />
            <Field label="Taxa (bps)" type="number" value={tariffForm.percentBps} onChange={(e) => setTariffForm({ ...tariffForm, percentBps: Number(e.target.value) })} />
            <Field label="Fixo (centavos)" type="number" value={tariffForm.fixedCents} onChange={(e) => setTariffForm({ ...tariffForm, fixedCents: Number(e.target.value) })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Criar</button>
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
        <h2 className="text-lg font-medium">Links de pagamento</h2>
        {canWrite && (
          <form onSubmit={submit('/api/v1/payment-links',
            {
              kind: linkForm.kind,
              amountCents: Number(linkForm.amountCents),
              currency: 'BRL',
              description: linkForm.description || undefined,
              maxUses: linkForm.maxUses ? Number(linkForm.maxUses) : undefined,
              expiresAt: linkForm.expiresAt ? new Date(linkForm.expiresAt).toISOString() : undefined,
            },
            () => setLinkForm({ kind: 'static', amountCents: '', description: '', maxUses: '', expiresAt: '' }))}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-2 lg:grid-cols-6">
            <Select label="Tipo" value={linkForm.kind} onChange={(e) => setLinkForm({ ...linkForm, kind: e.target.value })}
              options={[
                { value: 'static', label: 'Pagamento único' },
                { value: 'recurring', label: 'Recorrente' },
              ]} />
            <Field label="Valor (centavos)" type="number" min={1} value={linkForm.amountCents}
              onChange={(e) => setLinkForm({ ...linkForm, amountCents: e.target.value })} required />
            <Field label="Descrição" value={linkForm.description}
              onChange={(e) => setLinkForm({ ...linkForm, description: e.target.value })} />
            <Field label="Usos máximos" type="number" min={1} value={linkForm.maxUses}
              onChange={(e) => setLinkForm({ ...linkForm, maxUses: e.target.value })} />
            <Field label="Expira em" type="datetime-local" value={linkForm.expiresAt}
              onChange={(e) => setLinkForm({ ...linkForm, expiresAt: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Gerar link</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Tipo', 'Valor', 'Descrição', 'Usos', 'Expira', 'Status', 'Ações']}
            rows={links.map((l) => [
              l.kind === 'recurring' ? 'Recorrente' : 'Pagamento único',
              fmtBRL(l.amountCents),
              l.description ?? '—',
              l.maxUses != null ? `${l.uses ?? 0}/${l.maxUses}` : String(l.uses ?? 0),
              l.expiresAt ? l.expiresAt.slice(0, 10) : '—',
              <span className={`rounded px-2 py-0.5 text-xs ${l.active ? 'bg-ok-400/10 text-ok-400' : 'bg-bad-400/10 text-bad-400'}`}>
                {l.active ? 'ativo' : 'revogado'}
              </span>,
              <div className="flex gap-2">
                <button type="button" onClick={() => copyPayLink(l)}
                  className="rounded border border-ink-600 px-2 py-1 text-xs text-fg-300 hover:bg-ink-800">
                  {copiedId === l.id ? 'Copiado!' : 'Copiar URL'}
                </button>
                {canWrite && l.active && (
                  <button type="button" onClick={revokeLink(l.id)}
                    className="rounded border border-ink-600 px-2 py-1 text-xs text-fg-300 hover:bg-ink-800">
                    Revogar
                  </button>
                )}
              </div>,
            ])}
            empty="Nenhum link." />
        </div>
      </section>
    </div>
  )
}
