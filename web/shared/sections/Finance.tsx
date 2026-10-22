import { useCallback, useEffect, useState } from 'react'
import { api, type FeesReport, type Payment, type Receivable, type ReconciliationReport, type SettlementRun, type VolumesReport, type WalletAccount } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

const kvRows = (rec?: Record<string, number>): React.ReactNode[][] =>
  Object.entries(rec ?? {}).map(([k, v]) => [
    k,
    typeof v === 'number' ? v.toLocaleString('pt-BR') : JSON.stringify(v),
  ])

export function Finance({ canWrite }: { canWrite: boolean }) {
  const [payments, setPayments] = useState<Payment[]>([])
  const [accounts, setAccounts] = useState<WalletAccount[]>([])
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
  const [fees, setFees] = useState<FeesReport | null>(null)
  const [volumes, setVolumes] = useState<VolumesReport | null>(null)
  const [reportsLoaded, setReportsLoaded] = useState(false)

  const loadReceivables = useCallback(async (status = '') => {
    const q = status ? `?status=${encodeURIComponent(status)}` : ''
    const data = await api<{ receivables: Receivable[] }>(`/api/v1/receivables${q}`)
    setReceivables(data.receivables ?? [])
  }, [])

  const load = useCallback(async () => {
    try {
      const [p, w] = await Promise.all([
        api<{ payments: Payment[] }>('/api/v1/payments'),
        api<{ accounts: WalletAccount[] }>('/api/v1/wallet/accounts'),
      ])
      setPayments(p.payments ?? [])
      setAccounts(w.accounts ?? [])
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
  }, [])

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

  const loadReports = async (e: React.FormEvent) => {
    e.preventDefault()
    // Reports are still stabilizing: tolerate partial failures and missing fields.
    const [f, v] = await Promise.allSettled([
      api<{ report: FeesReport }>(`/api/v1/reports/fees?period=${encodeURIComponent(reportPeriod)}`),
      api<{ report: VolumesReport }>(`/api/v1/reports/volumes?period=${encodeURIComponent(reportPeriod)}`),
    ])
    if (f.status === 'fulfilled') setFees(f.value.report ?? null)
    if (v.status === 'fulfilled') setVolumes(v.value.report ?? null)
    setReportsLoaded(true)
    const failed = [f, v].find((r) => r.status === 'rejected')
    if (failed && failed.status === 'rejected') {
      setError(failed.reason instanceof Error ? failed.reason.message : 'Erro ao carregar relatórios')
    }
  }

  return (
    <div className="space-y-8">
      <p className="rounded-lg border border-amber-800 bg-amber-950/40 px-4 py-2 text-sm text-amber-300">
        Ambiente sandbox — nenhuma cobrança real é processada.
      </p>
      {error && <p className="text-sm text-red-400">{error}</p>}

      <section>
        <h2 className="text-lg font-medium">Pagamentos (sandbox)</h2>
        {canWrite && (
          <form onSubmit={createPayment}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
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
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar cobrança</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {payments.map((p) => (
            <div key={p.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium uppercase">{p.method}</span>
                <span className="ml-3">{fmtBRL(p.amountCents)}</span>
                <span className="ml-3 rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-300">{p.status}</span>
                <span className="ml-2 rounded bg-amber-900/60 px-2 py-0.5 text-xs text-amber-300">sandbox</span>
              </div>
              {canWrite && p.status === 'authorized' && (
                <div className="flex gap-2">
                  <button onClick={setStatus(p.id, 'captured')}
                    className="rounded bg-emerald-700 px-3 py-1 text-xs text-white">Capturar</button>
                  <button onClick={setStatus(p.id, 'cancelled')}
                    className="rounded bg-red-800 px-3 py-1 text-xs text-white">Cancelar</button>
                </div>
              )}
            </div>
          ))}
          {payments.length === 0 && <p className="text-sm text-slate-500">Nenhum pagamento.</p>}
        </div>
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Wallet / Ledger</h2>
          {canWrite && (
            <button onClick={createAccount}
              className="rounded-lg border border-slate-700 px-3 py-1.5 text-sm text-slate-300 hover:bg-slate-800">
              Nova conta
            </button>
          )}
        </div>
        <div className="mt-4">
          <DataTable headers={['Tipo', 'Moeda', 'Saldo']}
            rows={accounts.map((a) => [a.kind, a.currency, fmtBRL(a.balanceCents)])}
            empty="Nenhuma conta." />
        </div>
        {canWrite && accounts.length > 0 && (
          <form onSubmit={postEntry}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-5">
            <Select label="Conta" value={ledgerForm.accountId} onChange={(e) => setLedgerForm({ ...ledgerForm, accountId: e.target.value })}
              options={accounts.map((a) => ({ value: a.id, label: a.kind }))} />
            <Select label="Direção" value={ledgerForm.direction} onChange={(e) => setLedgerForm({ ...ledgerForm, direction: e.target.value })}
              options={[{ value: 'credit', label: 'Crédito' }, { value: 'debit', label: 'Débito' }]} />
            <Field label="Valor (centavos)" type="number" value={ledgerForm.amountCents}
              onChange={(e) => setLedgerForm({ ...ledgerForm, amountCents: e.target.value })} required min={1} />
            <Field label="Referência" value={ledgerForm.reference}
              onChange={(e) => setLedgerForm({ ...ledgerForm, reference: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Lançar</button>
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
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
            <Select label="Conta" value={recForm.accountId}
              onChange={(e) => setRecForm({ ...recForm, accountId: e.target.value })}
              options={[{ value: '', label: 'Selecione' }, ...accounts.map((a) => ({ value: a.id, label: `${a.kind} (${fmtBRL(a.balanceCents)})` }))]}
              required />
            <Field label="Valor (centavos)" type="number" min={1} value={recForm.amountCents}
              onChange={(e) => setRecForm({ ...recForm, amountCents: e.target.value })} required />
            <Field label="Vencimento" type="date" value={recForm.dueDate}
              onChange={(e) => setRecForm({ ...recForm, dueDate: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar recebível</button>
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
                className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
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
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Período" type="month" value={reconPeriod}
              onChange={(e) => setReconPeriod(e.target.value)} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
                Executar reconciliação
              </button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {reports.map((r) => (
            <div key={r.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{r.period}</span>
                <span className="ml-3 text-slate-400">capturado {fmtBRL(r.capturedCents)}</span>
                <span className="ml-3 text-slate-400">liquidado {fmtBRL(r.settledCents)}</span>
                <span className="ml-3 text-xs text-slate-500">{r.createdAt.slice(0, 16)}</span>
              </div>
              <span className={`rounded px-2 py-0.5 text-xs ${
                r.divergentCount > 0 ? 'bg-red-900/60 text-red-300' : 'bg-emerald-900/60 text-emerald-300'
              }`}>
                {r.divergentCount} divergência{r.divergentCount === 1 ? '' : 's'}
              </span>
            </div>
          ))}
          {reports.length === 0 && <p className="text-sm text-slate-500">Nenhum relatório de reconciliação.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Relatórios</h2>
        <form onSubmit={loadReports} className="mt-4 flex items-end gap-3">
          <div className="w-48">
            <Field label="Período" type="month" value={reportPeriod}
              onChange={(e) => setReportPeriod(e.target.value)} required />
          </div>
          <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
            Consultar
          </button>
        </form>
        {reportsLoaded && (
          <div className="mt-4 grid gap-6 lg:grid-cols-2">
            <div>
              <h3 className="text-sm font-medium text-slate-300">
                Taxas por nível — {fees?.period ?? reportPeriod}
              </h3>
              <div className="mt-3">
                <DataTable headers={['Nível', 'Volume', 'Taxa']}
                  rows={(fees?.byLevel ?? []).map((l) => [
                    String(l.level),
                    l.amountCents != null ? fmtBRL(l.amountCents) : '—',
                    l.feeCents != null ? fmtBRL(l.feeCents) : '—',
                  ])}
                  empty="Sem dados de taxas para o período." />
              </div>
              {fees && (
                <p className="mt-3 text-sm text-slate-300">
                  Total de taxas: <span className="font-medium">{fees.totalFeeCents != null ? fmtBRL(fees.totalFeeCents) : '—'}</span>
                </p>
              )}
            </div>
            <div>
              <h3 className="text-sm font-medium text-slate-300">
                Volumes — {volumes?.period ?? reportPeriod}
              </h3>
              {volumes && (
                <div className="mt-3 flex flex-wrap gap-x-6 gap-y-2 text-sm">
                  <span className="text-slate-400">
                    Liquidado: <span className="font-medium text-emerald-300">
                      {volumes.settledCents != null ? fmtBRL(volumes.settledCents) : '—'}
                    </span>
                  </span>
                  <span className="text-slate-400">
                    Pendente: <span className="font-medium text-amber-300">
                      {volumes.outstandingCents != null ? fmtBRL(volumes.outstandingCents) : '—'}
                    </span>
                  </span>
                </div>
              )}
              <div className="mt-3">
                <DataTable headers={['Método', 'Pagamentos']}
                  rows={kvRows(volumes?.paymentsByMethod)}
                  empty="Sem dados por método." />
              </div>
              <div className="mt-3">
                <DataTable headers={['Status', 'Pagamentos']}
                  rows={kvRows(volumes?.paymentsByStatus)}
                  empty="Sem dados por status." />
              </div>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
