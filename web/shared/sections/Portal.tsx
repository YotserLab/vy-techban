import { useCallback, useEffect, useState } from 'react'
import {
  api,
  type Anticipation,
  type Payment,
  type PaymentLink,
  type Receivable,
  type ReconciliationReport,
  type SettlementRun,
  type WalletAccount,
} from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { StatCard } from '@shared/components/StatCard'
import { Field, Select } from '@shared/components/Field'

export type PortalView =
  | 'overview'
  | 'receivables'
  | 'settlements'
  | 'links'
  | 'sales'
  | 'reconciliation'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

const fmtDate = (iso?: string) => (iso ? iso.slice(0, 10) : '—')
const fmtDateTime = (iso?: string) => (iso ? iso.slice(0, 16).replace('T', ' ') : '—')
const shortId = (id?: string) => (id ? id.slice(0, 8) : '—')

// Statuses that still count as money to receive.
const OPEN_RECEIVABLE = new Set(['pending', 'scheduled', 'available'])
const CAPTURED_PAYMENT = new Set(['captured', 'authorized'])

const statusStyles: Record<string, { label: string; cls: string }> = {
  authorized: { label: 'Autorizado', cls: 'bg-info-400/10 text-info-400' },
  captured: { label: 'Capturado', cls: 'bg-ok-400/10 text-ok-400' },
  settled: { label: 'Liquidado', cls: 'bg-ok-400/10 text-ok-400' },
  paid: { label: 'Pago', cls: 'bg-ok-400/10 text-ok-400' },
  approved: { label: 'Aprovada', cls: 'bg-ok-400/10 text-ok-400' },
  pending: { label: 'Pendente', cls: 'bg-warn-400/10 text-warn-400' },
  scheduled: { label: 'Agendado', cls: 'bg-warn-400/10 text-warn-400' },
  requested: { label: 'Solicitada', cls: 'bg-info-400/10 text-info-400' },
  simulated: { label: 'Simulada', cls: 'bg-info-400/10 text-info-400' },
  cancelled: { label: 'Cancelado', cls: 'bg-bad-400/10 text-bad-400' },
  failed: { label: 'Falhou', cls: 'bg-bad-400/10 text-bad-400' },
  revoked: { label: 'Revogado', cls: 'bg-bad-400/10 text-bad-400' },
}

function StatusPill({ status }: { status: string }) {
  const s = statusStyles[status] ?? { label: status, cls: 'bg-ink-800 text-fg-300' }
  return <span className={`rounded px-2 py-0.5 text-xs font-medium ${s.cls}`}>{s.label}</span>
}

function SandboxBadge() {
  return <span className="rounded bg-warn-400/10 px-2 py-0.5 text-xs text-warn-400">sandbox</span>
}

function SimBadge() {
  return <span className="rounded bg-info-400/10 px-2 py-0.5 text-xs text-info-400">simulação</span>
}

function PageHeader({ title, description }: { title: string; description: string }) {
  return (
    <div>
      <h1 className="text-lg font-semibold tracking-tight">{title}</h1>
      <p className="mt-1 text-sm text-fg-500">{description}</p>
    </div>
  )
}

const btnPrimary =
  'rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 transition-colors hover:bg-acc-300 disabled:opacity-50'
const btnGhost =
  'rounded-lg border border-ink-600 px-3 py-1.5 text-sm text-fg-300 transition-colors hover:bg-ink-800 hover:text-fg-100'
const btnDanger =
  'rounded-lg border border-bad-400/40 px-3 py-1.5 text-xs text-bad-400 transition-colors hover:bg-bad-400/10'
const formCard = 'grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5'

export function Portal({
  canApprove,
  view = 'overview',
  onNavigate,
}: {
  canApprove: boolean
  view?: PortalView
  onNavigate?: (view: PortalView) => void
}) {
  const [payments, setPayments] = useState<Payment[]>([])
  const [receivables, setReceivables] = useState<Receivable[]>([])
  const [runs, setRuns] = useState<SettlementRun[]>([])
  const [anticipations, setAnticipations] = useState<Anticipation[]>([])
  const [reports, setReports] = useState<ReconciliationReport[]>([])
  const [links, setLinks] = useState<PaymentLink[]>([])
  const [accounts, setAccounts] = useState<WalletAccount[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [recForm, setRecForm] = useState({ accountId: '', paymentId: '', amountCents: '', dueDate: '' })
  const [settleUpTo, setSettleUpTo] = useState(() => new Date().toISOString().slice(0, 10))
  const [reconPeriod, setReconPeriod] = useState(() => new Date().toISOString().slice(0, 7))
  const [linkForm, setLinkForm] = useState({
    kind: 'single', amountCents: '', description: '', maxUses: '', expiresAt: '',
  })
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)

  // Anticipation simulator state — backend only simulates, nothing real moves.
  const [simTarget, setSimTarget] = useState<Receivable | null>(null)
  const [simRequested, setSimRequested] = useState('')
  const [simFeeBps, setSimFeeBps] = useState('150')
  const [simResult, setSimResult] = useState<Anticipation | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const [p, r, s, a, rep, l, w] = await Promise.allSettled([
      api<{ payments: Payment[] }>('/api/v1/payments'),
      api<{ receivables: Receivable[] }>('/api/v1/receivables'),
      api<{ runs: SettlementRun[] }>('/api/v1/settlements'),
      api<{ anticipations: Anticipation[] }>('/api/v1/anticipations'),
      api<{ reports: ReconciliationReport[] }>('/api/v1/reconciliation'),
      api<{ links: PaymentLink[] }>('/api/v1/payment-links'),
      api<{ accounts: WalletAccount[] }>('/api/v1/wallet/accounts'),
    ])
    if (p.status === 'fulfilled') setPayments(p.value.payments ?? [])
    if (r.status === 'fulfilled') setReceivables(r.value.receivables ?? [])
    if (s.status === 'fulfilled') setRuns(s.value.runs ?? [])
    if (a.status === 'fulfilled') setAnticipations(a.value.anticipations ?? [])
    if (rep.status === 'fulfilled') setReports(rep.value.reports ?? [])
    if (l.status === 'fulfilled') setLinks(l.value.links ?? [])
    if (w.status === 'fulfilled') setAccounts(w.value.accounts ?? [])
    const failed = [p, r, s, a, rep, l, w].find((x) => x.status === 'rejected')
    setError(
      failed && failed.status === 'rejected'
        ? failed.reason instanceof Error
          ? failed.reason.message
          : 'Erro ao carregar dados'
        : null,
    )
    setLoading(false)
  }, [])

  useEffect(() => { load() }, [load])

  const fail = (err: unknown, fallback: string) =>
    setError(err instanceof Error ? err.message : fallback)

  // ---- derived data ----------------------------------------------------
  const sortedPayments = [...payments].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
  const capturedCents = payments
    .filter((p) => CAPTURED_PAYMENT.has(p.status))
    .reduce((acc, p) => acc + p.amountCents, 0)
  const toReceiveCents = receivables
    .filter((r) => OPEN_RECEIVABLE.has(r.status))
    .reduce((acc, r) => acc + r.amountCents, 0)
  const settledCents = runs.reduce((acc, r) => acc + r.settledCents, 0)
  const activeLinks = links.filter((l) => l.active)

  // ---- actions ----------------------------------------------------------
  const createReceivable = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/receivables', {
        method: 'POST',
        body: JSON.stringify({
          accountId: recForm.accountId,
          paymentId: recForm.paymentId || undefined,
          amountCents: Number(recForm.amountCents),
          dueDate: recForm.dueDate,
        }),
      })
      setRecForm({ accountId: '', paymentId: '', amountCents: '', dueDate: '' })
      setNotice('Recebível criado.')
      await load()
    } catch (err) {
      fail(err, 'Erro ao criar recebível')
    }
  }

  const openSimulator = (r: Receivable) => {
    setSimTarget(r)
    setSimRequested(String(r.amountCents))
    setSimFeeBps('150')
    setSimResult(null)
  }

  const simulateAnticipation = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!simTarget) return
    setBusy('anticipation')
    try {
      const res = await api<{ anticipation: Anticipation }>('/api/v1/anticipations', {
        method: 'POST',
        body: JSON.stringify({
          receivableId: simTarget.id,
          requestedCents: Number(simRequested),
          feeBps: Number(simFeeBps),
        }),
      })
      setSimResult(res.anticipation ?? null)
      setNotice('Antecipação simulada — nenhum valor real foi movimentado.')
      await load()
    } catch (err) {
      fail(err, 'Erro ao simular antecipação')
    } finally {
      setBusy(null)
    }
  }

  const runSettlement = async () => {
    setBusy('settlement')
    try {
      const res = await api<{ run: { settledCount: number; settledCents: number } }>(
        '/api/v1/settlements/run',
        { method: 'POST', body: JSON.stringify({ upTo: settleUpTo }) },
      )
      setNotice(
        `Liquidação executada: ${res.run?.settledCount ?? 0} recebível(is), ${fmtBRL(res.run?.settledCents ?? 0)}.`,
      )
      await load()
    } catch (err) {
      fail(err, 'Erro ao executar liquidação')
    } finally {
      setBusy(null)
    }
  }

  const createLink = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/payment-links', {
        method: 'POST',
        body: JSON.stringify({
          kind: linkForm.kind,
          amountCents: Number(linkForm.amountCents),
          currency: 'BRL',
          description: linkForm.description || undefined,
          maxUses:
            linkForm.kind === 'multi' && linkForm.maxUses
              ? Number(linkForm.maxUses)
              : undefined,
          expiresAt: linkForm.expiresAt ? new Date(linkForm.expiresAt).toISOString() : undefined,
        }),
      })
      setLinkForm({ kind: 'single', amountCents: '', description: '', maxUses: '', expiresAt: '' })
      setNotice('Link de pagamento criado.')
      await load()
    } catch (err) {
      fail(err, 'Erro ao criar link')
    }
  }

  const copyCheckoutUrl = async (link: PaymentLink) => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/api/v1/pay/${link.token}`)
      setCopiedId(link.id)
      setTimeout(() => setCopiedId((cur) => (cur === link.id ? null : cur)), 2000)
    } catch {
      setError('Não foi possível copiar a URL do checkout')
    }
  }

  const revokeLink = async (link: PaymentLink) => {
    setBusy(`revoke:${link.id}`)
    try {
      await api(`/api/v1/payment-links/${link.id}/revoke`, { method: 'POST' })
      setNotice('Link revogado.')
      await load()
    } catch (err) {
      fail(err, 'Erro ao revogar link')
    } finally {
      setBusy(null)
    }
  }

  const runReconciliation = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy('reconciliation')
    try {
      await api('/api/v1/reconciliation/run', {
        method: 'POST',
        body: JSON.stringify({ period: reconPeriod }),
      })
      setNotice(`Reconciliação do período ${reconPeriod} executada.`)
      await load()
    } catch (err) {
      fail(err, 'Erro ao executar reconciliação')
    } finally {
      setBusy(null)
    }
  }

  // ---- views ------------------------------------------------------------
  const previewNetCents = () => {
    const req = Number(simRequested) || 0
    const fee = Number(simFeeBps) || 0
    return Math.max(0, req - Math.round((req * fee) / 10000))
  }

  const receivableRows = () =>
    receivables.map((r) => {
      const overdue = OPEN_RECEIVABLE.has(r.status) && r.dueDate.slice(0, 10) < new Date().toISOString().slice(0, 10)
      return [
        <span className="font-mono">{fmtBRL(r.amountCents)}</span>,
        <span className={overdue ? 'text-bad-400' : undefined}>{fmtDate(r.dueDate)}{overdue && ' · vencido'}</span>,
        <StatusPill status={r.status} />,
        <span className="font-mono text-fg-500">{shortId(r.paymentId)}</span>,
        <span className="text-fg-500">{fmtDateTime(r.createdAt)}</span>,
        OPEN_RECEIVABLE.has(r.status) ? (
          <button onClick={() => openSimulator(r)} className={btnGhost}>
            Simular antecipação
          </button>
        ) : (
          <span className="text-xs text-fg-600">—</span>
        ),
      ]
    })

  return (
    <div className="space-y-8">
      {error && (
        <p className="rounded-lg border border-bad-400/30 bg-bad-400/10 px-4 py-2 text-sm text-bad-400">
          {error}
        </p>
      )}
      {notice && !error && (
        <p className="rounded-lg border border-ok-400/30 bg-ok-400/10 px-4 py-2 text-sm text-ok-400">
          {notice}
        </p>
      )}
      {loading && <p className="text-sm text-fg-600">Carregando dados do parceiro…</p>}

      {view === 'overview' && (
        <div className="space-y-8">
          <PageHeader
            title="Visão geral"
            description="Posição financeira do parceiro no ambiente sandbox."
          />
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard label="Total capturado" value={fmtBRL(capturedCents)}
              sub={`${payments.filter((p) => CAPTURED_PAYMENT.has(p.status)).length} pagamento(s) capturado(s)/autorizado(s)`} />
            <StatCard label="A receber" value={fmtBRL(toReceiveCents)}
              sub={`${receivables.filter((r) => OPEN_RECEIVABLE.has(r.status)).length} recebível(is) em aberto`} />
            <StatCard label="Já liquidado" value={fmtBRL(settledCents)}
              sub={`${runs.length} execução(ões) de liquidação`} />
            <StatCard label="Links ativos" value={activeLinks.length}
              sub={`${links.length} link(s) no total`} />
          </section>

          <section>
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-medium">Últimas vendas</h2>
              {onNavigate && (
                <button onClick={() => onNavigate('sales')} className={btnGhost}>Ver todas</button>
              )}
            </div>
            <div className="mt-4">
              <DataTable
                headers={['Método', 'Valor', 'Status', 'Ambiente', 'Data']}
                rows={sortedPayments.slice(0, 5).map((p) => [
                  <span className="uppercase">{p.method}</span>,
                  <span className="font-mono">{fmtBRL(p.amountCents)}</span>,
                  <StatusPill status={p.status} />,
                  p.sandbox ? <SandboxBadge /> : <span className="text-xs text-fg-600">—</span>,
                  <span className="text-fg-500">{fmtDateTime(p.createdAt)}</span>,
                ])}
                empty="Nenhuma venda registrada ainda."
              />
            </div>
          </section>

          {onNavigate && (
            <section>
              <h2 className="text-lg font-medium">Ações rápidas</h2>
              <div className="mt-4 flex flex-wrap gap-3">
                <button onClick={() => onNavigate('links')} className={btnPrimary}>
                  Novo link de pagamento
                </button>
                <button onClick={() => onNavigate('receivables')} className={btnGhost}>
                  Criar recebível
                </button>
                <button onClick={() => onNavigate('settlements')} className={btnGhost}>
                  Executar liquidação
                </button>
                <button onClick={() => onNavigate('reconciliation')} className={btnGhost}>
                  Reconciliar período
                </button>
              </div>
            </section>
          )}
        </div>
      )}

      {view === 'receivables' && (
        <div className="space-y-8">
          <PageHeader
            title="Recebíveis"
            description="Agenda de recebíveis do parceiro e simulação de antecipação."
          />
          <section>
            <h2 className="text-lg font-medium">Novo recebível</h2>
            {accounts.length === 0 ? (
              <p className="mt-4 rounded-lg border border-ink-700 bg-ink-900/50 px-4 py-3 text-sm text-fg-500">
                Nenhuma conta de liquidação encontrada — é preciso uma conta de wallet para registrar recebíveis.
              </p>
            ) : (
              <form onSubmit={createReceivable} className={`mt-4 ${formCard} sm:grid-cols-5`}>
                <Select label="Conta" value={recForm.accountId} required
                  onChange={(e) => setRecForm({ ...recForm, accountId: e.target.value })}
                  options={[
                    { value: '', label: 'Selecione' },
                    ...accounts.map((a) => ({ value: a.id, label: `${a.kind} · ${a.currency}` })),
                  ]} />
                <Field label="Pagamento (opcional)" value={recForm.paymentId}
                  onChange={(e) => setRecForm({ ...recForm, paymentId: e.target.value })}
                  placeholder="id do pagamento" />
                <Field label="Valor (centavos)" type="number" min={1} value={recForm.amountCents}
                  onChange={(e) => setRecForm({ ...recForm, amountCents: e.target.value })} required />
                <Field label="Vencimento" type="date" value={recForm.dueDate}
                  onChange={(e) => setRecForm({ ...recForm, dueDate: e.target.value })} required />
                <div className="flex items-end">
                  <button className={btnPrimary}>Criar recebível</button>
                </div>
              </form>
            )}
          </section>

          <section>
            <h2 className="text-lg font-medium">Agenda</h2>
            <div className="mt-4">
              <DataTable
                headers={['Valor', 'Vencimento', 'Status', 'Pagamento', 'Criado em', 'Ações']}
                rows={receivableRows()}
                empty="Nenhum recebível — crie o primeiro acima."
              />
            </div>
          </section>

          {simTarget && (
            <section className="rounded-xl border border-info-400/30 bg-ink-900/50 p-5">
              <div className="flex items-center gap-3">
                <h2 className="text-lg font-medium">Simular antecipação</h2>
                <SimBadge />
              </div>
              <p className="mt-1 text-sm text-fg-500">
                Recebível <span className="font-mono">{shortId(simTarget.id)}</span> ·{' '}
                {fmtBRL(simTarget.amountCents)} · vence {fmtDate(simTarget.dueDate)}.
                Esta é uma simulação — nenhum valor real é movimentado.
              </p>
              <form onSubmit={simulateAnticipation} className="mt-4 grid gap-4 sm:grid-cols-4">
                <Field label="Valor solicitado (centavos)" type="number" min={1}
                  max={simTarget.amountCents} value={simRequested}
                  onChange={(e) => setSimRequested(e.target.value)} required />
                <Field label="Taxa (bps)" type="number" min={0} value={simFeeBps}
                  onChange={(e) => setSimFeeBps(e.target.value)} required />
                <div className="flex items-end gap-2">
                  <button disabled={busy === 'anticipation'} className={btnPrimary}>
                    {busy === 'anticipation' ? 'Simulando…' : 'Simular'}
                  </button>
                  <button type="button" onClick={() => { setSimTarget(null); setSimResult(null) }}
                    className={btnGhost}>
                    Fechar
                  </button>
                </div>
                <div className="flex items-end pb-1 text-sm">
                  <span className="text-fg-500">
                    Líquido estimado:{' '}
                    <span className="font-mono font-medium text-fg-100">{fmtBRL(previewNetCents())}</span>
                  </span>
                </div>
              </form>
              {simResult && (
                <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-2 rounded-lg border border-ink-700 bg-ink-950 px-4 py-3 text-sm">
                  <SimBadge />
                  <span className="text-fg-500">
                    Solicitado: <span className="font-mono text-fg-100">{fmtBRL(simResult.requestedCents)}</span>
                  </span>
                  <span className="text-fg-500">
                    Taxa: <span className="font-mono text-fg-100">{(simResult.feeBps / 100).toFixed(2)}%</span>
                  </span>
                  <span className="text-fg-500">
                    Líquido: <span className="font-mono font-medium text-ok-400">{fmtBRL(simResult.netCents)}</span>
                  </span>
                  <StatusPill status={simResult.status} />
                </div>
              )}
            </section>
          )}
        </div>
      )}

      {view === 'settlements' && (
        <div className="space-y-8">
          <PageHeader
            title="Liquidações"
            description="Execuções de liquidação e antecipações simuladas."
          />
          <section>
            <div className="flex flex-wrap items-end justify-between gap-4">
              <h2 className="text-lg font-medium">Execuções</h2>
              {canApprove && (
                <div className="flex items-end gap-2">
                  <Field label="Liquidar até" type="date" value={settleUpTo}
                    onChange={(e) => setSettleUpTo(e.target.value)} />
                  <button onClick={runSettlement} disabled={busy === 'settlement' || !settleUpTo}
                    className={btnPrimary}>
                    {busy === 'settlement' ? 'Executando…' : 'Executar liquidação'}
                  </button>
                </div>
              )}
            </div>
            {!canApprove && (
              <p className="mt-2 text-xs text-fg-600">
                Execução de liquidação requer permissão de aprovação.
              </p>
            )}
            <div className="mt-4">
              <DataTable
                headers={['Run', 'Liquidar até', 'Recebíveis', 'Total liquidado', 'Executado em']}
                rows={runs.map((r) => [
                  <span className="font-mono text-fg-500">{shortId(r.id)}</span>,
                  fmtDate(r.upTo),
                  String(r.settledCount),
                  <span className="font-mono">{fmtBRL(r.settledCents)}</span>,
                  <span className="text-fg-500">{fmtDateTime(r.createdAt)}</span>,
                ])}
                empty="Nenhuma execução de liquidação ainda."
              />
            </div>
          </section>

          <section>
            <div className="flex items-center gap-3">
              <h2 className="text-lg font-medium">Antecipações</h2>
              <SimBadge />
            </div>
            <p className="mt-1 text-sm text-fg-500">
              Solicitações de antecipação registradas como simulação — sem movimentação financeira real.
            </p>
            <div className="mt-4">
              <DataTable
                headers={['Recebível', 'Solicitado', 'Taxa', 'Líquido', 'Status', 'Criado em']}
                rows={anticipations.map((a) => [
                  <span className="font-mono text-fg-500">{shortId(a.receivableId)}</span>,
                  <span className="font-mono">{fmtBRL(a.requestedCents)}</span>,
                  <span className="font-mono">{(a.feeBps / 100).toFixed(2)}%</span>,
                  <span className="font-mono text-ok-400">{fmtBRL(a.netCents)}</span>,
                  <StatusPill status={a.status} />,
                  <span className="text-fg-500">{fmtDateTime(a.createdAt)}</span>,
                ])}
                empty="Nenhuma antecipação simulada — use “Simular antecipação” em Recebíveis."
              />
            </div>
          </section>
        </div>
      )}

      {view === 'links' && (
        <div className="space-y-8">
          <PageHeader
            title="Links de pagamento"
            description="Checkout hospedado para cobranças por link."
          />
          <section>
            <h2 className="text-lg font-medium">Novo link</h2>
            <form onSubmit={createLink} className={`mt-4 ${formCard} sm:grid-cols-5`}>
              <Select label="Tipo" value={linkForm.kind}
                onChange={(e) => setLinkForm({ ...linkForm, kind: e.target.value })}
                options={[
                  { value: 'single', label: 'Uso único' },
                  { value: 'multi', label: 'Múltiplos usos' },
                ]} />
              <Field label="Valor (centavos)" type="number" min={1} value={linkForm.amountCents}
                onChange={(e) => setLinkForm({ ...linkForm, amountCents: e.target.value })} required />
              <Field label="Descrição" value={linkForm.description}
                onChange={(e) => setLinkForm({ ...linkForm, description: e.target.value })}
                placeholder="ex.: Pedido #1234" />
              {linkForm.kind === 'multi' ? (
                <Field label="Máx. de usos" type="number" min={1} value={linkForm.maxUses}
                  onChange={(e) => setLinkForm({ ...linkForm, maxUses: e.target.value })} />
              ) : (
                <Field label="Expira em (opcional)" type="datetime-local" value={linkForm.expiresAt}
                  onChange={(e) => setLinkForm({ ...linkForm, expiresAt: e.target.value })} />
              )}
              <div className="flex items-end">
                <button className={btnPrimary}>Criar link</button>
              </div>
              {linkForm.kind === 'multi' && (
                <Field label="Expira em (opcional)" type="datetime-local" value={linkForm.expiresAt}
                  onChange={(e) => setLinkForm({ ...linkForm, expiresAt: e.target.value })} />
              )}
            </form>
          </section>

          <section>
            <h2 className="text-lg font-medium">Links</h2>
            <div className="mt-4">
              <DataTable
                headers={['Descrição', 'Valor', 'Tipo', 'Token', 'Usos', 'Expira', 'Status', 'Ações']}
                rows={links.map((l) => [
                  l.description || <span className="text-fg-600">—</span>,
                  <span className="font-mono">{fmtBRL(l.amountCents)}</span>,
                  l.kind === 'multi' ? 'Múltiplo' : 'Único',
                  <span className="font-mono text-fg-500">{shortId(l.token)}…</span>,
                  <span className="font-mono">{l.uses ?? 0}{l.maxUses ? `/${l.maxUses}` : ''}</span>,
                  <span className="text-fg-500">{l.expiresAt ? fmtDateTime(l.expiresAt) : '—'}</span>,
                  l.active ? <StatusPill status="active" /> : <StatusPill status="revoked" />,
                  <span className="flex gap-2">
                    <button onClick={() => copyCheckoutUrl(l)} className={btnGhost}>
                      {copiedId === l.id ? 'Copiado!' : 'Copiar URL'}
                    </button>
                    {canApprove && l.active && (
                      <button onClick={() => revokeLink(l)} disabled={busy === `revoke:${l.id}`}
                        className={btnDanger}>
                        Revogar
                      </button>
                    )}
                  </span>,
                ])}
                empty="Nenhum link criado — gere o primeiro acima."
              />
            </div>
          </section>
        </div>
      )}

      {view === 'sales' && (
        <div className="space-y-8">
          <PageHeader
            title="Vendas"
            description="Pagamentos capturados pelo parceiro no ambiente sandbox."
          />
          <DataTable
            headers={['Método', 'Valor', 'Status', 'Ambiente', 'Data']}
            rows={sortedPayments.map((p) => [
              <span className="uppercase">{p.method}</span>,
              <span className="font-mono">{fmtBRL(p.amountCents)}</span>,
              <StatusPill status={p.status} />,
              p.sandbox ? <SandboxBadge /> : <span className="text-xs text-fg-600">—</span>,
              <span className="text-fg-500">{fmtDateTime(p.createdAt)}</span>,
            ])}
            empty="Nenhuma venda registrada ainda."
          />
        </div>
      )}

      {view === 'reconciliation' && (
        <div className="space-y-8">
          <PageHeader
            title="Reconciliação"
            description="Capturado vs. liquidado por período."
          />
          <section>
            <form onSubmit={runReconciliation} className={`${formCard} sm:grid-cols-3`}>
              <Field label="Período" type="month" value={reconPeriod}
                onChange={(e) => setReconPeriod(e.target.value)} required />
              <div className="flex items-end">
                <button disabled={busy === 'reconciliation'} className={btnPrimary}>
                  {busy === 'reconciliation' ? 'Executando…' : 'Executar reconciliação'}
                </button>
              </div>
            </form>
            <div className="mt-4">
              <DataTable
                headers={['Período', 'Capturado', 'Liquidado', 'Diferença', 'Divergências', 'Gerado em']}
                rows={reports.map((r) => {
                  const diff = r.capturedCents - r.settledCents
                  return [
                    <span className="font-mono">{r.period}</span>,
                    <span className="font-mono">{fmtBRL(r.capturedCents)}</span>,
                    <span className="font-mono">{fmtBRL(r.settledCents)}</span>,
                    <span className={`font-mono font-medium ${diff === 0 ? 'text-ok-400' : 'text-bad-400'}`}>
                      {diff === 0 ? '—' : fmtBRL(diff)}
                    </span>,
                    <span className={`font-mono ${r.divergentCount > 0 ? 'text-bad-400' : 'text-ok-400'}`}>
                      {r.divergentCount}
                    </span>,
                    <span className="text-fg-500">{fmtDateTime(r.createdAt)}</span>,
                  ]
                })}
                empty="Nenhum relatório — execute a reconciliação de um período acima."
              />
            </div>
          </section>
        </div>
      )}
    </div>
  )
}
