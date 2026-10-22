import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError, type Partner, type Tariff } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'
import { StatCard } from '@shared/components/StatCard'
import { StatusBadge } from '@shared/components/StatusBadge'

// Contratos reais do commercial-service — fonte:
// services/commercial-service/internal/domain/service.go e
// internal/adapters/httpapi/router.go. Os tipos compartilhados em
// @shared/lib/api expõem um subconjunto dos campos retornados, então os
// payloads completos são declarados aqui.
type Proposal = {
  id: string
  partnerId?: string
  personId?: string
  title: string
  amountCents?: number
  status: string
  reason?: string
  createdBy?: string
  decidedBy?: string
  decidedAt?: string
  createdAt: string
  updatedAt?: string
}

type Representative = {
  id: string
  partnerId?: string
  userId?: string
  name: string
  code: string
  status: string
  createdAt?: string
}

// Status possíveis de Proposal. POST /api/v1/proposals cria já como
// "submitted"; "draft" só existe para registros semeados/legados.
const columns = [
  { status: 'draft', label: 'Rascunho', dot: 'bg-fg-600' },
  { status: 'submitted', label: 'Submetida', dot: 'bg-info-400' },
  { status: 'approved', label: 'Aprovada', dot: 'bg-ok-400' },
  { status: 'rejected', label: 'Rejeitada', dot: 'bg-bad-400' },
  { status: 'cancelled', label: 'Cancelada', dot: 'bg-warn-400' },
] as const

const statusLabels: Record<string, string> = Object.fromEntries(
  columns.map((c) => [c.status, c.label]),
)

// proposalSources do domínio: approved|rejected <- submitted;
// cancelled <- submitted|draft. Transição via
// POST /api/v1/proposals/{id}/decision {status, reason?}.
const decisionTargets: Record<string, string[]> = {
  draft: ['cancelled'],
  submitted: ['approved', 'rejected', 'cancelled'],
}

const fmtBRL = (cents?: number) =>
  cents == null ? '—' : (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

const fmtDate = (iso?: string) => {
  if (!iso) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('pt-BR')
}

export function CRM({ canWrite, canApprove }: { canWrite: boolean; canApprove?: boolean }) {
  // A decisão exige o escopo commercial:approve no router. O call site
  // atual só passa canWrite, então o fallback mantém a ação disponível —
  // o backend continua sendo a autoridade final (403 -> mensagem).
  const canDecide = canApprove ?? canWrite

  const [proposals, setProposals] = useState<Proposal[]>([])
  const [reps, setReps] = useState<Representative[]>([])
  const [tariffs, setTariffs] = useState<Tariff[]>([])
  const [partners, setPartners] = useState<Partner[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [columnFilter, setColumnFilter] = useState('')
  const [actingId, setActingId] = useState<string | null>(null)
  const [propForm, setPropForm] = useState({ title: '', amount: '', partnerId: '' })
  const [repForm, setRepForm] = useState({ name: '', code: '', partnerId: '' })
  const formRef = useRef<HTMLFormElement>(null)

  const partnerNames = useMemo(
    () => new Map(partners.map((p) => [p.id, p.name])),
    [partners],
  )
  const partnerLabel = (id?: string) => (id ? partnerNames.get(id) ?? '—' : '—')

  const load = useCallback(async () => {
    try {
      const [p, r, t] = await Promise.all([
        api<{ proposals: Proposal[] }>('/api/v1/proposals'),
        api<{ representatives: Representative[] }>('/api/v1/representatives'),
        api<{ tariffs: Tariff[] }>('/api/v1/tariffs'),
      ])
      setProposals(p.proposals ?? [])
      setReps(r.representatives ?? [])
      setTariffs(t.tariffs ?? [])
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
    // Parceiros só resolvem nomes nos cards e populam os selects; a rota
    // exige partners:read, então a falha é silenciosa.
    api<{ partners: Partner[] }>('/api/v1/partners')
      .then((d) => setPartners(d.partners ?? []))
      .catch(() => setPartners([]))
  }, [load])

  const focusForm = () => {
    formRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    formRef.current?.querySelector('input')?.focus()
  }

  const createProposal = async (e: React.FormEvent) => {
    e.preventDefault()
    const parsed = propForm.amount.trim() ? Number(propForm.amount.replace(',', '.')) : NaN
    try {
      await api('/api/v1/proposals', {
        method: 'POST',
        body: JSON.stringify({
          title: propForm.title,
          amountCents: Number.isFinite(parsed) ? Math.round(parsed * 100) : undefined,
          partnerId: propForm.partnerId || undefined,
        }),
      })
      setPropForm({ title: '', amount: '', partnerId: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar proposta')
    }
  }

  const createRep = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/representatives', {
        method: 'POST',
        body: JSON.stringify({
          name: repForm.name,
          code: repForm.code,
          partnerId: repForm.partnerId || undefined,
        }),
      })
      setRepForm({ name: '', code: '', partnerId: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar representante')
    }
  }

  const decide = (id: string) => async (e: React.ChangeEvent<HTMLSelectElement>) => {
    const status = e.target.value
    e.target.value = ''
    if (!status) return
    setActingId(id)
    try {
      await api(`/api/v1/proposals/${id}/decision`, {
        method: 'POST',
        body: JSON.stringify({ status }),
      })
      await load()
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 403
          ? 'Decidir propostas exige o escopo commercial:approve.'
          : err instanceof Error ? err.message : 'Erro ao mover proposta',
      )
    } finally {
      setActingId(null)
    }
  }

  const openProposals = proposals.filter((p) => p.status === 'draft' || p.status === 'submitted')
  const openCents = openProposals.reduce((s, p) => s + (p.amountCents ?? 0), 0)
  const approved = proposals.filter((p) => p.status === 'approved')
  const approvedCents = approved.reduce((s, p) => s + (p.amountCents ?? 0), 0)

  const visibleColumns = columns.filter((c) => !columnFilter || c.status === columnFilter)
  const byStatus = (status: string) =>
    proposals
      .filter((p) => p.status === status)
      .sort((a, b) => b.createdAt.localeCompare(a.createdAt))

  const partnerOptions = [
    { value: '', label: 'Nenhum' },
    ...partners.map((p) => ({ value: p.id, label: p.name })),
  ]

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-bad-400">{error}</p>}

      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Pipeline aberto" value={fmtBRL(openCents)}
          sub={`${openProposals.length} proposta${openProposals.length === 1 ? '' : 's'} em aberto`} />
        <StatCard label="Aprovadas" value={approved.length} sub={fmtBRL(approvedCents)} />
        <StatCard label="Total de propostas" value={proposals.length} />
        <StatCard label="Representantes" value={reps.length} />
      </section>

      <section>
        <h2 className="text-lg font-medium">Nova proposta</h2>
        {canWrite ? (
          <form ref={formRef} onSubmit={createProposal}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-4">
            <Field label="Título" value={propForm.title}
              onChange={(e) => setPropForm({ ...propForm, title: e.target.value })} required />
            <Field label="Valor (R$)" type="number" min="0" step="0.01" value={propForm.amount}
              onChange={(e) => setPropForm({ ...propForm, amount: e.target.value })} />
            <Select label="Parceiro" value={propForm.partnerId}
              onChange={(e) => setPropForm({ ...propForm, partnerId: e.target.value })}
              options={partnerOptions} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Criar proposta</button>
            </div>
          </form>
        ) : (
          <p className="mt-4 text-sm text-fg-600">Somente leitura.</p>
        )}
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Pipeline de propostas</h2>
          <div className="w-48">
            <Select label="Estágio" value={columnFilter} onChange={(e) => setColumnFilter(e.target.value)}
              options={[
                { value: '', label: 'Todos' },
                ...columns.map((c) => ({ value: c.status, label: c.label })),
              ]} />
          </div>
        </div>
        {loading ? (
          <p className="mt-4 text-sm text-fg-500">Carregando pipeline…</p>
        ) : proposals.length === 0 ? (
          <div className="mt-4 rounded-xl border border-dashed border-ink-700 bg-ink-900/40 p-8 text-center">
            <p className="text-sm text-fg-500">Nenhuma proposta no pipeline.</p>
            {canWrite && (
              <button onClick={focusForm}
                className="mt-3 rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
                Criar primeira proposta
              </button>
            )}
          </div>
        ) : (
          <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
            {visibleColumns.map((col) => {
              const items = byStatus(col.status)
              return (
                <div key={col.status} className="rounded-xl border border-ink-700 bg-ink-900/40 p-4">
                  <div className="flex items-center justify-between">
                    <h3 className="flex items-center gap-2 text-sm font-medium text-fg-300">
                      <span className={`size-2 rounded-full ${col.dot}`} />
                      {col.label}
                    </h3>
                    <span className="rounded bg-ink-800 px-2 py-0.5 text-xs text-fg-500">{items.length}</span>
                  </div>
                  <div className="mt-3 space-y-2">
                    {items.map((p) => {
                      const targets = decisionTargets[p.status] ?? []
                      return (
                        <div key={p.id}
                          className="rounded-lg border border-ink-700 bg-ink-950/60 px-3 py-2 text-sm">
                          <div className="font-medium text-fg-100">{p.title}</div>
                          <div className="mt-0.5 font-mono text-[13px] text-fg-300">{fmtBRL(p.amountCents)}</div>
                          <div className="mt-1 flex items-center justify-between gap-2 text-xs text-fg-600">
                            <span className="truncate">{partnerLabel(p.partnerId)}</span>
                            <span>{fmtDate(p.createdAt)}</span>
                          </div>
                          {p.reason && (
                            <div className="mt-1 text-xs text-fg-500">Motivo: {p.reason}</div>
                          )}
                          {canDecide && targets.length > 0 && (
                            <select
                              value=""
                              disabled={actingId === p.id}
                              onChange={decide(p.id)}
                              className="mt-2 w-full rounded-md border border-ink-600 bg-ink-900 px-2 py-1 text-xs text-fg-300 outline-none focus:border-acc-400/70 disabled:opacity-50"
                            >
                              <option value="">Mover para…</option>
                              {targets.map((t) => (
                                <option key={t} value={t}>{statusLabels[t]}</option>
                              ))}
                            </select>
                          )}
                        </div>
                      )
                    })}
                    {items.length === 0 && <p className="text-xs text-fg-600">Vazio.</p>}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </section>

      <section>
        <h2 className="text-lg font-medium">Representantes</h2>
        {canWrite && (
          <form onSubmit={createRep}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-4">
            <Field label="Nome" value={repForm.name}
              onChange={(e) => setRepForm({ ...repForm, name: e.target.value })} required />
            <Field label="Código" value={repForm.code}
              onChange={(e) => setRepForm({ ...repForm, code: e.target.value })} required />
            <Select label="Parceiro" value={repForm.partnerId}
              onChange={(e) => setRepForm({ ...repForm, partnerId: e.target.value })}
              options={partnerOptions} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Adicionar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Nome', 'Código', 'Parceiro', 'Status', 'Criado em']}
            rows={reps.map((r) => [
              r.name,
              r.code,
              partnerLabel(r.partnerId),
              <StatusBadge status={r.status} />,
              fmtDate(r.createdAt),
            ])}
            empty="Nenhum representante cadastrado." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Tarifas ativas</h2>
        <div className="mt-4">
          <DataTable headers={['Nome', 'Nível', 'Taxa', 'Fixo', 'Versão']}
            rows={tariffs.filter((t) => t.active).map((t) => [
              t.name,
              `N${t.level}`,
              `${(t.percentBps / 100).toFixed(2)}%`,
              fmtBRL(t.fixedCents),
              `v${t.version}`,
            ])}
            empty="Nenhuma tarifa ativa." />
        </div>
      </section>
    </div>
  )
}
