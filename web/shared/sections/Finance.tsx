import { useCallback, useEffect, useState } from 'react'
import { api, type Anticipation, type Payment, type Receivable, type ReconciliationReport, type SettlementRun, type WalletAccount } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

export function Finance({ canWrite }: { canWrite: boolean }) {
  const [payments, setPayments] = useState<Payment[]>([])
  const [accounts, setAccounts] = useState<WalletAccount[]>([])
  const [balances, setBalances] = useState<Record<string, number>>({})
  const [receivables, setReceivables] = useState<Receivable[]>([])
  const [runs, setRuns] = useState<SettlementRun[]>([])
  const [reports, setReports] = useState<ReconciliationReport[]>([])
  const [error, setError] = useState<string | null>(null)
  const [payForm, setPayForm] = useState({ method: 'pix', amountCents: '', externalId: '' })
  const [ledgerForm, setLedgerForm] = useState({ accountId: '', direction: 'credit', amountCents: '', reference: '' })
  const [recForm, setRecForm] = useState({ accountId: '', amountCents: '', dueDate: '' })
  const [recStatus, setRecStatus] = useState('')
  const [settleUpTo, setSettleUpTo] = useState('')
  const [reconPeriod, setReconPeriod] = useState('')
  const [reportPeriod, setReportPeriod] = useState(() => new Date().toISOString().slice(0, 7))
  const [reportData, setReportData] = useState<{
    payments: Payment[]
    receivables: Receivable[]
    anticipations: Anticipation[]
  } | null>(null)

  const loadReceivables = useCallback(async (status = '') => {
    const q = status ? `?status=${encodeURIComponent(status)}` : ''
    const data = await api<{ receivables: Receivable[] }>(`/api/v1/receivables${q}`)
    setReceivables(data.receivables ?? [])
  }, [])

  // O saldo não vem no payload da conta — é derivado do ledger e exposto
  // apenas em GET /wallet/accounts/{id}/balance. Falhas por conta são
  // ignoradas: a linha exibe '—' quando o saldo não pôde ser obtido.
  const loadBalances = useCallback(async (list: WalletAccount[]) => {
    const entries = await Promise.all(
      list.map(async (a) => {
        try {
          const b = await api<{ balanceCents: number }>(`/api/v1/wallet/accounts/${a.id}/balance`)
          return [a.id, b.balanceCents] as const
        } catch {
          return null
        }
      }),
    )
    setBalances(Object.fromEntries(entries.filter((e): e is readonly [string, number] => e !== null)))
  }, [])

  const load = useCallback(async () => {
    try {
      const [p, w] = await Promise.all([
        api<{ payments: Payment[] }>('/api/v1/payments'),
        api<{ accounts: WalletAccount[] }>('/api/v1/wallet/accounts'),
      ])
      setPayments(p.payments ?? [])
      const accs = w.accounts ?? []
      setAccounts(accs)
      void loadBalances(accs)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
    try {
      const [r, s, rep] = await Promise.all([
        api<{ receivables: Receivable[] }>('/api/v1/receivables'),
        api<{ runs: SettlementRun[] }>('/api/v1/settlements'),
        api<{ reports: ReconciliationReport[] }>('/api/v1/reconciliation'),
      ])
      setReceivables(r.receivables ?? [])
      setRuns(s.runs ?? [])
      setReports(rep.reports ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [loadBalances])

  useEffect(() => { load() }, [load])

  const createPayment = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/payments', {
        method: 'POST',
        body: JSON.stringify({
          method: payForm.method,
          amountCents: Number(payForm.amountCents),
          externalId: payForm.externalId,
        }),
      })
      setPayForm({ method: 'pix', amountCents: '', externalId: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar pagamento')
    }
  }

  const createAccount = async () => {
    try {
      await api('/api/v1/wallet/accounts', { method: 'POST', body: JSON.stringify({ kind: 'settlement' }) })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar conta')
    }
  }

  const postEntry = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/wallet/entries', {
        method: 'POST',
        body: JSON.stringify({ ...ledgerForm, amountCents: Number(ledgerForm.amountCents) }),
      })
      setLedgerForm({ accountId: '', direction: 'credit', amountCents: '', reference: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao lançar')
    }
  }

  const setStatus = (id: string, status: string) => async () => {
    try {
      await api(`/api/v1/payments/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro')
    }
  }

  const createReceivable = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/receivables', {
        method: 'POST',
        body: JSON.stringify({
          accountId: recForm.accountId,
          amountCents: Number(recForm.amountCents),
          dueDate: recForm.dueDate,
        }),
      })
      setRecForm({ accountId: '', amountCents: '', dueDate: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar recebível')
    }
  }

  const filterReceivables = (status: string) => {
    setRecStatus(status)
    loadReceivables(status).catch((err) =>
      setError(err instanceof Error ? err.message : 'Erro ao carregar recebíveis'))
  }

  const runSettlement = async () => {
    try {
      await api('/api/v1/settlements/run', {
        method: 'POST',
        body: JSON.stringify({ upTo: settleUpTo }),
      })
      setSettleUpTo('')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao executar liquidação')
    }
  }

  const runReconciliation = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/reconciliation/run', {
        method: 'POST',
        body: JSON.stringify({ period: reconPeriod }),
      })
      setReconPeriod('')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao reconciliar')
    }
  }

  // There are no dedicated report endpoints: both reports are derived
  // client-side from real resources (payments, receivables, anticipations)
  // filtered by the selected month (YYYY-MM). The sources are fetched
  // unfiltered so the report is not affected by the receivables UI filter.
  const loadReports = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const [p, r, a] = await Promise.all([
        api<{ payments: Payment[] }>('/api/v1/payments'),
        api<{ receivables: Receivable[] }>('/api/v1/receivables'),
        api<{ anticipations: Anticipation[] }>('/api/v1/anticipations'),
      ])
      setReportData({
        payments: p.payments ?? [],
        receivables: r.receivables ?? [],
        anticipations: a.anticipations ?? [],
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar relatórios')
    }
  }

  const inPeriod = (iso?: string) => (iso ?? '').slice(0, 7) === reportPeriod

  const groupPayments = (key: (p: Payment) => string) =>
    (reportData?.payments ?? [])
      .filter((p) => inPeriod(p.createdAt))
      .reduce<Record<string, { count: number; cents: number }>>((acc, p) => {
        const k = key(p)
        acc[k] = { count: (acc[k]?.count ?? 0) + 1, cents: (acc[k]?.cents ?? 0) + p.amountCents }
        return acc
      }, {})

  const groupRows = (rec: Record<string, { count: number; cents: number }>): React.ReactNode[][] =>
    Object.entries(rec)
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([k, v]) => [k, String(v.count), fmtBRL(v.cents)])

  const byMethodRows = groupRows(groupPayments((p) => p.method))
  const byStatusRows = groupRows(groupPayments((p) => p.status))

  const periodReceivables = (reportData?.receivables ?? []).filter((r) => inPeriod(r.dueDate))
  const settledCents = periodReceivables
    .filter((r) => r.status === 'settled')
    .reduce((sum, r) => sum + r.amountCents, 0)
  const outstandingCents = periodReceivables
    .filter((r) => r.status !== 'settled')
    .reduce((sum, r) => sum + r.amountCents, 0)

  const periodAnticipations = (reportData?.anticipations ?? []).filter((a) => inPeriod(a.createdAt))
  const totalFeeCents = periodAnticipations
    .reduce((sum, a) => sum + Math.max(0, a.requestedCents - a.netCents), 0)

  return (
    <div className="space-y-8">
      <p className="rounded-lg border border-warn-400/30 bg-warn-400/10 px-4 py-2 text-sm text-warn-400">
        Ambiente sandbox — nenhuma cobrança real é processada.
      </p>
      {error && <p className="text-sm text-bad-400">{error}</p>}

      <section>
        <h2 className="text-lg font-medium">Pagamentos (sandbox)</h2>
        {canWrite && (
          <form onSubmit={createPayment}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-4">
            <Select label="Método" value={payForm.method} onChange={(e) => setPayForm({ ...payForm, method: e.target.value })}
              options={[
                { value: 'pix', label: 'Pix' },
                { value: 'card', label: 'Cartão' },
                { value: 'boleto', label: 'Boleto' },
              ]} />
            <Field label="Valor (centavos)" type="number" value={payForm.amountCents}
              onChange={(e) => setPayForm({ ...payForm, amountCents: e.target.value })} required min={1} />
            <Field label="Referência externa" value={payForm.externalId}
              onChange={(e) => setPayForm({ ...payForm, externalId: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Criar cobrança</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {payments.map((p) => (
            <div key={p.id} className="flex items-center justify-between rounded-lg border border-ink-700 px-4 py-3 text-sm">
              <div>
                <span className="font-medium uppercase">{p.method}</span>
                <span className="ml-3">{fmtBRL(p.amountCents)}</span>
                <span className="ml-3 rounded bg-ink-800 px-2 py-0.5 text-xs text-fg-300">{p.status}</span>
                <span className="ml-2 rounded bg-warn-400/10 px-2 py-0.5 text-xs text-warn-400">sandbox</span>
              </div>
              {canWrite && p.status === 'authorized' && (
                <div className="flex gap-2">
                  <button onClick={setStatus(p.id, 'captured')}
                    className="rounded bg-acc-500 px-3 py-1 text-xs text-ink-950">Capturar</button>
                  <button onClick={setStatus(p.id, 'cancelled')}
                    className="rounded bg-bad-400/30 px-3 py-1 text-xs text-fg-100">Cancelar</button>
                </div>
              )}
            </div>
          ))}
          {payments.length === 0 && <p className="text-sm text-fg-600">Nenhum pagamento.</p>}
        </div>
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Wallet / Ledger</h2>
          {canWrite && (
            <button onClick={createAccount}
              className="rounded-lg border border-ink-600 px-3 py-1.5 text-sm text-fg-300 hover:bg-ink-800">
              Nova conta
            </button>
          )}
        </div>
        <div className="mt-4">
          <DataTable headers={['Tipo', 'Moeda', 'Saldo']}
            rows={accounts.map((a) => [
              a.kind,
              a.currency,
              balances[a.id] !== undefined ? fmtBRL(balances[a.id]) : '—',
            ])}
            empty="Nenhuma conta." />
        </div>
        {canWrite && accounts.length > 0 && (
          <form onSubmit={postEntry}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-5">
            <Select label="Conta" value={ledgerForm.accountId} onChange={(e) => setLedgerForm({ ...ledgerForm, accountId: e.target.value })}
              options={accounts.map((a) => ({ value: a.id, label: a.kind }))} />
            <Select label="Direção" value={ledgerForm.direction} onChange={(e) => setLedgerForm({ ...ledgerForm, direction: e.target.value })}
              options={[{ value: 'credit', label: 'Crédito' }, { value: 'debit', label: 'Débito' }]} />
            <Field label="Valor (centavos)" type="number" value={ledgerForm.amountCents}
              onChange={(e) => setLedgerForm({ ...ledgerForm, amountCents: e.target.value })} required min={1} />
            <Field label="Referência" value={ledgerForm.reference}
              onChange={(e) => setLedgerForm({ ...ledgerForm, reference: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Lançar</button>
            </div>
          </form>
        )}
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Recebíveis</h2>
          <div className="w-44">
            <Select label="Status" value={recStatus} onChange={(e) => filterReceivables(e.target.value)}
              options={[
                { value: '', label: 'Todos' },
                { value: 'scheduled', label: 'Agendado' },
                { value: 'settled', label: 'Liquidado' },
              ]} />
          </div>
        </div>
        {canWrite && accounts.length > 0 && (
          <form onSubmit={createReceivable}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-4">
            <Select label="Conta" value={recForm.accountId}
              onChange={(e) => setRecForm({ ...recForm, accountId: e.target.value })}
              options={[{ value: '', label: 'Selecione' }, ...accounts.map((a) => ({
                value: a.id,
                label: balances[a.id] !== undefined ? `${a.kind} (${fmtBRL(balances[a.id])})` : a.kind,
              }))]}
              required />
            <Field label="Valor (centavos)" type="number" min={1} value={recForm.amountCents}
              onChange={(e) => setRecForm({ ...recForm, amountCents: e.target.value })} required />
            <Field label="Vencimento" type="date" value={recForm.dueDate}
              onChange={(e) => setRecForm({ ...recForm, dueDate: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">Criar recebível</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Conta', 'Valor', 'Vencimento', 'Status', 'Criado em']}
            rows={receivables.map((r) => [
              r.accountId.slice(0, 8),
              fmtBRL(r.amountCents),
              r.dueDate.slice(0, 10),
              r.status,
              r.createdAt.slice(0, 16),
            ])}
            empty="Nenhum recebível." />
        </div>
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Liquidação (settlement)</h2>
          {canWrite && (
            <div className="flex items-end gap-2">
              <Field label="Liquidar até" type="date" value={settleUpTo}
                onChange={(e) => setSettleUpTo(e.target.value)} />
              <button onClick={runSettlement}
                className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
                Executar liquidação
              </button>
            </div>
          )}
        </div>
        <div className="mt-4">
          <DataTable headers={['Run', 'Até', 'Recebíveis liquidados', 'Total', 'Executado em']}
            rows={runs.map((r) => [
              r.id.slice(0, 8),
              r.upTo.slice(0, 10),
              String(r.settledCount),
              fmtBRL(r.settledCents),
              r.createdAt.slice(0, 16),
            ])}
            empty="Nenhuma execução de liquidação." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Reconciliação</h2>
        {canWrite && (
          <form onSubmit={runReconciliation}
            className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-3">
            <Field label="Período" type="month" value={reconPeriod}
              onChange={(e) => setReconPeriod(e.target.value)} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
                Executar reconciliação
              </button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {reports.map((r) => (
            <div key={r.id} className="flex items-center justify-between rounded-lg border border-ink-700 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{r.period}</span>
                <span className="ml-3 text-fg-500">capturado {fmtBRL(r.capturedCents)}</span>
                <span className="ml-3 text-fg-500">liquidado {fmtBRL(r.settledCents)}</span>
                <span className="ml-3 text-xs text-fg-600">{r.createdAt.slice(0, 16)}</span>
              </div>
              <span className={`rounded px-2 py-0.5 text-xs ${
                r.divergentCount > 0 ? 'bg-bad-400/10 text-bad-400' : 'bg-ok-400/10 text-ok-400'
              }`}>
                {r.divergentCount} divergência{r.divergentCount === 1 ? '' : 's'}
              </span>
            </div>
          ))}
          {reports.length === 0 && <p className="text-sm text-fg-600">Nenhum relatório de reconciliação.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Relatórios</h2>
        <form onSubmit={loadReports} className="mt-4 flex items-end gap-3">
          <div className="w-48">
            <Field label="Período" type="month" value={reportPeriod}
              onChange={(e) => setReportPeriod(e.target.value)} required />
          </div>
          <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
            Consultar
          </button>
        </form>
        {reportData && (
          <div className="mt-4 grid gap-6 lg:grid-cols-2">
            <div>
              <h3 className="text-sm font-medium text-fg-300">
                Antecipações e taxas — {reportPeriod}
              </h3>
              <div className="mt-3">
                <DataTable headers={['Recebível', 'Solicitado', 'Taxa', '%', 'Líquido', 'Status']}
                  rows={periodAnticipations.map((a) => [
                    a.receivableId.slice(0, 8),
                    fmtBRL(a.requestedCents),
                    fmtBRL(a.requestedCents - a.netCents),
                    `${(a.feeBps / 100).toFixed(2)}%`,
                    fmtBRL(a.netCents),
                    a.status,
                  ])}
                  empty="Nenhuma antecipação no período." />
              </div>
              <p className="mt-3 text-sm text-fg-300">
                Total de taxas: <span className="font-medium">{fmtBRL(totalFeeCents)}</span>
              </p>
            </div>
            <div>
              <h3 className="text-sm font-medium text-fg-300">
                Volumes — {reportPeriod}
              </h3>
              <p className="mt-1 text-xs text-fg-600">
                Recebíveis com vencimento em {reportPeriod}.
              </p>
              <div className="mt-3 flex flex-wrap gap-x-6 gap-y-2 text-sm">
                <span className="text-fg-500">
                  Liquidado: <span className="font-medium text-ok-400">{fmtBRL(settledCents)}</span>
                </span>
                <span className="text-fg-500">
                  Pendente: <span className="font-medium text-warn-400">{fmtBRL(outstandingCents)}</span>
                </span>
              </div>
              <div className="mt-3">
                <DataTable headers={['Método', 'Pagamentos', 'Total']}
                  rows={byMethodRows}
                  empty="Sem dados por método." />
              </div>
              <div className="mt-3">
                <DataTable headers={['Status', 'Pagamentos', 'Total']}
                  rows={byStatusRows}
                  empty="Sem dados por status." />
              </div>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
