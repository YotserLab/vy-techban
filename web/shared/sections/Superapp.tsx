import { useCallback, useEffect, useState } from 'react'
import {
  ArrowDownLeft,
  ArrowUpRight,
  Barcode,
  CalendarClock,
  CreditCard,
  Eye,
  EyeOff,
  Gift,
  Package,
  Plus,
  ReceiptText,
  RefreshCw,
  Repeat,
  Send,
  ShieldCheck,
  Star,
  Wallet,
  Zap,
} from 'lucide-react'
import { api, type Person } from '@shared/lib/api'
import { Field, Select } from '@shared/components/Field'

export type SuperappView = 'home' | 'extrato' | 'pagar' | 'agenda' | 'pontos' | 'produtos'

// ---------------------------------------------------------------------------
// API shapes — mirror the service contracts (wallet, charge, debit, benefits,
// products). Balances are not embedded in accounts: they come from
// GET /wallet/accounts/{id}/balance.
// ---------------------------------------------------------------------------

type Account = {
  id: string
  personId?: string
  partnerId?: string
  kind: string
  currency: string
  createdAt: string
}

type Entry = {
  id: string
  accountId: string
  direction: 'credit' | 'debit'
  amountCents: number
  reference?: string
  paymentId?: string
  createdAt: string
}

type Scheduled = {
  id: string
  accountId: string
  beneficiary: string
  amountCents: number
  scheduledFor: string
  status: string
  createdAt: string
}

type Payment = {
  id: string
  method: string
  amountCents: number
  currency: string
  status: string
  sandbox: boolean
  externalId?: string
  createdAt: string
}

type Debit = {
  id: string
  personId: string
  planId?: string
  amountCents: number
  dayOfMonth: number
  status: string
  nextRun?: string
  createdAt: string
}

type Offer = {
  id: string
  partnerName: string
  title: string
  category: string
  pointsCost?: number
  priceCents?: number
  available: boolean
}

type Plan = {
  id: string
  name: string
  description?: string
  monthlyCents: number
  active: boolean
}

type Quote = {
  kind: string
  amountCents: number
  feeBps: number
  premiumCents: number
  currency: string
  reference: string
  sandbox: boolean
}

type Contract = {
  id: string
  kind: string
  personId?: string
  externalRef?: string
  status: string
  premiumCents?: number
  createdAt: string
}

// ---------------------------------------------------------------------------
// Formatting + labels
// ---------------------------------------------------------------------------

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

const fmtDate = (iso?: string) =>
  iso ? new Date(iso).toLocaleDateString('pt-BR') : '—'

const fmtDateTime = (iso?: string) =>
  iso
    ? new Date(iso).toLocaleString('pt-BR', {
        day: '2-digit',
        month: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
      })
    : '—'

const fmtPts = (n: number) => `${n.toLocaleString('pt-BR')} pts`

// Parses a pt-BR money input ("1.234,56" ou "1234.56") into cents.
const parseBRL = (raw: string): number | null => {
  const t = raw.trim()
  if (!t) return null
  const norm = t.includes(',') ? t.replace(/\./g, '').replace(',', '.') : t
  const n = Number(norm)
  return Number.isFinite(n) && n > 0 ? Math.round(n * 100) : null
}

const newIdemKey = () =>
  typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `idem-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`

const accountKind: Record<string, string> = {
  checking: 'Conta corrente',
  savings: 'Poupança',
  settlement: 'Conta de liquidação',
}

const methodMeta: Record<string, { label: string; Icon: typeof Zap }> = {
  pix: { label: 'Pix', Icon: Zap },
  boleto: { label: 'Boleto', Icon: Barcode },
  card: { label: 'Cartão', Icon: CreditCard },
}

const productKind: Record<string, string> = {
  insurance: 'Seguro',
  capitalization: 'Capitalização',
  credit: 'Crédito',
}

const statusLabel: Record<string, string> = {
  authorized: 'autorizado',
  captured: 'capturado',
  cancelled: 'cancelado',
  failed: 'falhou',
  scheduled: 'agendado',
  active: 'ativo',
  quoted: 'cotado',
  paid: 'pago',
  executed: 'executado',
}

type Tone = 'ok' | 'info' | 'warn' | 'bad' | 'mute'

const statusTone: Record<string, Tone> = {
  authorized: 'info',
  scheduled: 'info',
  captured: 'ok',
  active: 'ok',
  paid: 'ok',
  executed: 'ok',
  quoted: 'warn',
  failed: 'bad',
  cancelled: 'mute',
}

const tones: Record<Tone, string> = {
  ok: 'border-ok-400/30 bg-ok-400/10 text-ok-400',
  info: 'border-info-400/30 bg-info-400/10 text-info-400',
  warn: 'border-warn-400/30 bg-warn-400/10 text-warn-400',
  bad: 'border-bad-400/30 bg-bad-400/10 text-bad-400',
  mute: 'border-ink-600 bg-ink-800 text-fg-500',
}

function Pill({ tone = 'mute', children }: { tone?: Tone; children: React.ReactNode }) {
  return (
    <span className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium ${tones[tone]}`}>
      {children}
    </span>
  )
}

function StatusPill({ status }: { status: string }) {
  return <Pill tone={statusTone[status] ?? 'mute'}>{statusLabel[status] ?? status}</Pill>
}

function SectionTitle({ title, hint }: { title: string; hint?: string }) {
  return (
    <div>
      <h2 className="text-base font-semibold tracking-tight">{title}</h2>
      {hint && <p className="mt-0.5 text-xs text-fg-600">{hint}</p>}
    </div>
  )
}

function EmptyState({ text, action }: { text: string; action?: React.ReactNode }) {
  return (
    <div className="rounded-xl border border-dashed border-ink-600 bg-ink-900/40 px-4 py-8 text-center">
      <p className="text-sm text-fg-600">{text}</p>
      {action && <div className="mt-3">{action}</div>}
    </div>
  )
}

const card = 'rounded-xl border border-ink-700 bg-ink-900'
const btnPrimary =
  'rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 transition-colors hover:bg-acc-300 disabled:opacity-50'
const btnGhost =
  'rounded-lg border border-ink-600 px-3 py-1.5 text-xs text-fg-300 transition-colors hover:bg-ink-800 disabled:opacity-50'

// ---------------------------------------------------------------------------
// Superapp — canal do cliente final (app do banco). Todas as operações são
// sandbox; nenhuma integração externa real é chamada.
// ---------------------------------------------------------------------------

export function Superapp({
  canWrite,
  view,
  onNavigate,
  userName,
}: {
  canWrite: boolean
  view: SuperappView
  onNavigate: (view: SuperappView) => void
  userName?: string
}) {
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [persons, setPersons] = useState<Person[]>([])
  const [personId, setPersonId] = useState('')
  const [accounts, setAccounts] = useState<Account[]>([])
  const [balances, setBalances] = useState<Record<string, number>>({})
  const [accountId, setAccountId] = useState('')
  const [entries, setEntries] = useState<Entry[]>([])
  const [payments, setPayments] = useState<Payment[]>([])
  const [scheduled, setScheduled] = useState<Scheduled[]>([])
  const [debits, setDebits] = useState<Debit[]>([])
  const [points, setPoints] = useState<{ accountId: string; balance: number } | null>(null)
  const [offers, setOffers] = useState<Offer[]>([])
  const [plans, setPlans] = useState<Plan[]>([])
  const [contracts, setContracts] = useState<Contract[]>([])

  const [hidden, setHidden] = useState(false)
  const [entryFilter, setEntryFilter] = useState<'all' | 'credit' | 'debit'>('all')
  const [quote, setQuote] = useState<Quote | null>(null)

  const [payForm, setPayForm] = useState({ method: 'pix', amount: '', externalId: '' })
  const [entryForm, setEntryForm] = useState({ direction: 'credit', amount: '', reference: '' })
  const [schedForm, setSchedForm] = useState({ beneficiary: '', amount: '', date: '' })
  const [debitForm, setDebitForm] = useState({ amount: '', day: '', planId: '' })
  const [pointsForm, setPointsForm] = useState({ direction: 'earn', points: '', reason: '' })
  const [quoteForm, setQuoteForm] = useState({ kind: 'insurance', amount: '' })

  // ---- loaders ------------------------------------------------------------

  const refreshBalances = useCallback(async (list: Account[]) => {
    const pairs = await Promise.all(
      list.map(async (a) => {
        try {
          const b = await api<{ balanceCents: number }>(`/api/v1/wallet/accounts/${a.id}/balance`)
          return [a.id, b.balanceCents] as const
        } catch {
          return [a.id, 0] as const
        }
      }),
    )
    setBalances(Object.fromEntries(pairs))
  }, [])

  const refreshEntries = useCallback(async (accId: string) => {
    if (!accId) {
      setEntries([])
      return
    }
    try {
      const d = await api<{ entries: Entry[] }>(
        `/api/v1/wallet/entries?accountId=${encodeURIComponent(accId)}`,
      )
      setEntries(d.entries ?? [])
    } catch {
      setEntries([])
    }
  }, [])

  const refreshPoints = useCallback(async (pid: string) => {
    if (!pid) {
      setPoints(null)
      return
    }
    try {
      const d = await api<{ accountId: string; balance: number }>(
        `/api/v1/points?personId=${encodeURIComponent(pid)}`,
      )
      setPoints({ accountId: d.accountId, balance: d.balance })
    } catch {
      setPoints(null)
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    const [per, acc, pay, sch, deb, off, pla, con] = await Promise.allSettled([
      api<{ persons: Person[] }>('/api/v1/persons'),
      api<{ accounts: Account[] }>('/api/v1/wallet/accounts'),
      api<{ payments: Payment[] }>('/api/v1/payments'),
      api<{ scheduledPayments: Scheduled[] }>('/api/v1/scheduled-payments'),
      api<{ debits: Debit[] }>('/api/v1/recurring-debits'),
      api<{ offers: Offer[] }>('/api/v1/marketplace'),
      api<{ plans: Plan[] }>('/api/v1/plans'),
      api<{ contracts: Contract[] }>('/api/v1/products/contracts'),
    ])
    const accs = acc.status === 'fulfilled' ? (acc.value.accounts ?? []) : []
    const ppl = per.status === 'fulfilled' ? (per.value.persons ?? []) : []
    setAccounts(accs)
    setPersons(ppl)
    if (pay.status === 'fulfilled') setPayments(pay.value.payments ?? [])
    if (sch.status === 'fulfilled') setScheduled(sch.value.scheduledPayments ?? [])
    if (deb.status === 'fulfilled') setDebits(deb.value.debits ?? [])
    if (off.status === 'fulfilled') setOffers(off.value.offers ?? [])
    if (pla.status === 'fulfilled') setPlans(pla.value.plans ?? [])
    if (con.status === 'fulfilled') setContracts(con.value.contracts ?? [])
    setPersonId((prev) => (ppl.some((p) => p.id === prev) ? prev : (ppl[0]?.id ?? '')))
    setAccountId((prev) => (accs.some((a) => a.id === prev) ? prev : (accs[0]?.id ?? '')))
    await refreshBalances(accs)
    setLoading(false)
  }, [refreshBalances])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    void refreshEntries(accountId)
  }, [accountId, refreshEntries])

  useEffect(() => {
    void refreshPoints(personId)
  }, [personId, refreshPoints])

  // ---- helpers --------------------------------------------------------------

  const account = accounts.find((a) => a.id === accountId) ?? accounts[0]
  const balance = account ? (balances[account.id] ?? 0) : 0
  const personName = (id?: string) => persons.find((p) => p.id === id)?.name
  const planName = (id?: string) => plans.find((p) => p.id === id)?.name
  const firstName = (userName || personName(personId) || '').split(' ')[0]

  const sortedEntries = [...entries].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
  const visibleEntries =
    entryFilter === 'all' ? sortedEntries : sortedEntries.filter((e) => e.direction === entryFilter)
  const sortedPayments = [...payments].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
  const activeContracts = contracts.filter((c) => c.status !== 'cancelled')

  const run = async (fn: () => Promise<void>, okMsg: string) => {
    setError(null)
    setNotice(null)
    setBusy(true)
    try {
      await fn()
      setNotice(okMsg)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Operação falhou')
    } finally {
      setBusy(false)
    }
  }

  const goPay = (method: string) => {
    setPayForm((f) => ({ ...f, method }))
    onNavigate('pagar')
  }

  // ---- mutations ------------------------------------------------------------

  const createAccount = () =>
    run(async () => {
      await api('/api/v1/wallet/accounts', {
        method: 'POST',
        body: JSON.stringify({ kind: 'checking', currency: 'BRL', personId: personId || undefined }),
      })
      await load()
    }, 'Conta corrente criada.')

  const submitEntry = (e: React.FormEvent) => {
    e.preventDefault()
    const cents = parseBRL(entryForm.amount)
    if (!account || !cents) {
      setError('Selecione a conta e informe um valor válido.')
      return
    }
    void run(async () => {
      await api('/api/v1/wallet/entries', {
        method: 'POST',
        body: JSON.stringify({
          accountId: account.id,
          direction: entryForm.direction,
          amountCents: cents,
          reference: entryForm.reference.trim() || 'Lançamento manual (sandbox)',
        }),
      })
      setEntryForm({ direction: 'credit', amount: '', reference: '' })
      await Promise.all([refreshEntries(account.id), refreshBalances(accounts)])
    }, 'Lançamento registrado no ledger.')
  }

  const submitPayment = (e: React.FormEvent) => {
    e.preventDefault()
    const cents = parseBRL(payForm.amount)
    if (!cents) {
      setError('Informe um valor válido em reais.')
      return
    }
    void run(async () => {
      const res = await api<{ payment: Payment; replayed: boolean }>('/api/v1/payments', {
        method: 'POST',
        body: JSON.stringify({
          method: payForm.method,
          amountCents: cents,
          currency: 'BRL',
          externalId: payForm.externalId.trim() || `superapp-${Date.now().toString(36)}`,
          idempotencyKey: newIdemKey(),
          personId: personId || undefined,
        }),
      })
      setPayments((prev) => [res.payment, ...prev.filter((p) => p.id !== res.payment.id)])
      setPayForm((f) => ({ method: f.method, amount: '', externalId: '' }))
    }, 'Pagamento registrado (sandbox) — status autorizado.')
  }

  const submitScheduled = (e: React.FormEvent) => {
    e.preventDefault()
    const cents = parseBRL(schedForm.amount)
    if (!account || !cents || !schedForm.beneficiary.trim() || !schedForm.date) {
      setError('Preencha beneficiário, valor e data.')
      return
    }
    void run(async () => {
      const res = await api<{ scheduledPayment: Scheduled }>('/api/v1/scheduled-payments', {
        method: 'POST',
        body: JSON.stringify({
          accountId: account.id,
          beneficiary: schedForm.beneficiary.trim(),
          amountCents: cents,
          scheduledFor: new Date(`${schedForm.date}T12:00:00`).toISOString(),
        }),
      })
      setScheduled((prev) => [res.scheduledPayment, ...prev])
      setSchedForm({ beneficiary: '', amount: '', date: '' })
    }, 'Pagamento agendado.')
  }

  const submitDebit = (e: React.FormEvent) => {
    e.preventDefault()
    const cents = parseBRL(debitForm.amount)
    const day = Number(debitForm.day)
    if (!personId || !cents || !Number.isInteger(day) || day < 1 || day > 28) {
      setError('Informe um valor válido e um dia entre 1 e 28.')
      return
    }
    void run(async () => {
      const res = await api<{ debit: Debit }>('/api/v1/recurring-debits', {
        method: 'POST',
        body: JSON.stringify({
          personId,
          amountCents: cents,
          dayOfMonth: day,
          planId: debitForm.planId || undefined,
        }),
      })
      setDebits((prev) => [res.debit, ...prev])
      setDebitForm({ amount: '', day: '', planId: '' })
    }, 'Débito automático cadastrado.')
  }

  const submitPoints = (e: React.FormEvent) => {
    e.preventDefault()
    const pts = Number(pointsForm.points)
    if (!personId || !Number.isInteger(pts) || pts <= 0) {
      setError('Informe uma quantidade de pontos válida.')
      return
    }
    void run(async () => {
      await api('/api/v1/points', {
        method: 'POST',
        body: JSON.stringify({
          personId,
          direction: pointsForm.direction,
          points: pts,
          reason: pointsForm.reason.trim() || 'Movimentação pelo app (sandbox)',
        }),
      })
      setPointsForm({ direction: 'earn', points: '', reason: '' })
      await refreshPoints(personId)
    }, 'Pontos movimentados.')
  }

  const redeemOffer = (offer: Offer) => {
    if (!personId) return
    void run(async () => {
      await api('/api/v1/marketplace/consents', {
        method: 'POST',
        body: JSON.stringify({ offerId: offer.id, personId, source: 'superapp', granted: true }),
      })
    }, `Interesse registrado em "${offer.title}" — consentimento salvo.`)
  }

  const submitQuote = (e: React.FormEvent) => {
    e.preventDefault()
    const cents = parseBRL(quoteForm.amount)
    if (!cents) {
      setError('Informe um valor válido para simular.')
      return
    }
    void run(async () => {
      const q = new URLSearchParams({ kind: quoteForm.kind, amountCents: String(cents) })
      if (personId) q.set('personId', personId)
      const res = await api<{ quote: Quote }>(`/api/v1/products/quote?${q}`)
      setQuote(res.quote)
    }, 'Cotação gerada (sandbox).')
  }

  const hireContract = () => {
    if (!quote || !personId) return
    void run(async () => {
      const res = await api<{ contract: Contract }>('/api/v1/products/contracts', {
        method: 'POST',
        body: JSON.stringify({
          kind: quote.kind,
          personId,
          externalRef: quote.reference,
          premiumCents: quote.premiumCents,
        }),
      })
      setContracts((prev) => [res.contract, ...prev])
      setQuote(null)
      setQuoteForm((f) => ({ ...f, amount: '' }))
    }, 'Contratação registrada (sandbox).')
  }

  const cancelContract = (id: string) =>
    void run(async () => {
      await api(`/api/v1/products/contracts/${id}/cancel`, { method: 'POST' })
      setContracts((prev) =>
        prev.map((c) => (c.id === id ? { ...c, status: 'cancelled' } : c)),
      )
    }, 'Contrato cancelado.')

  // ---- shared rows ------------------------------------------------------------

  const entryRow = (e: Entry) => (
    <li key={e.id} className="flex items-center gap-3 px-4 py-3">
      <span
        className={`grid size-9 shrink-0 place-items-center rounded-full ${
          e.direction === 'credit' ? 'bg-ok-400/10 text-ok-400' : 'bg-bad-400/10 text-bad-400'
        }`}
      >
        {e.direction === 'credit' ? <ArrowDownLeft size={16} /> : <ArrowUpRight size={16} />}
      </span>
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm text-fg-100">{e.reference || 'Lançamento'}</p>
        <p className="text-xs text-fg-600">{fmtDateTime(e.createdAt)}</p>
      </div>
      <p
        className={`shrink-0 font-mono text-sm font-medium ${
          e.direction === 'credit' ? 'text-ok-400' : 'text-fg-300'
        }`}
      >
        {e.direction === 'credit' ? '+' : '−'}
        {fmtBRL(e.amountCents)}
      </p>
    </li>
  )

  const accountSelector = accounts.length > 1 && (
    <div className="flex flex-wrap gap-1.5">
      {accounts.map((a) => (
        <button
          key={a.id}
          onClick={() => setAccountId(a.id)}
          className={`rounded-full border px-3 py-1 text-xs transition-colors ${
            a.id === account?.id
              ? 'border-acc-400/50 bg-acc-400/10 text-acc-300'
              : 'border-ink-600 text-fg-500 hover:bg-ink-800'
          }`}
        >
          {accountKind[a.kind] ?? a.kind}
        </button>
      ))}
    </div>
  )

  // ---- views ----------------------------------------------------------------

  const homeView = (
    <>
      <div>
        <h1 className="text-xl font-semibold tracking-tight">
          Olá{firstName ? `, ${firstName}` : ''}
        </h1>
        <p className="mt-0.5 text-sm text-fg-500">
          {new Date().toLocaleDateString('pt-BR', {
            weekday: 'long',
            day: 'numeric',
            month: 'long',
          })}
        </p>
      </div>

      {account ? (
        <section className="relative overflow-hidden rounded-2xl border border-ink-700 bg-gradient-to-br from-acc-950 via-ink-900 to-ink-950 p-5">
          <div className="pointer-events-none absolute -right-16 -top-16 size-48 rounded-full bg-acc-400/10 blur-3xl" />
          <div className="relative">
            <div className="flex items-center justify-between">
              <p className="text-xs font-medium uppercase tracking-wider text-fg-500">
                Saldo disponível
              </p>
              <button
                onClick={() => setHidden((h) => !h)}
                className="rounded-md p-1 text-fg-500 transition-colors hover:bg-ink-800 hover:text-fg-300"
                aria-label={hidden ? 'Mostrar saldo' : 'Ocultar saldo'}
              >
                {hidden ? <EyeOff size={16} /> : <Eye size={16} />}
              </button>
            </div>
            <p className="mt-2 font-mono text-3xl font-semibold tracking-tight">
              {hidden ? '••••••' : fmtBRL(balance)}
            </p>
            <p className="mt-1 text-xs text-fg-600">
              {accountKind[account.kind] ?? account.kind} · {account.currency}
            </p>
            <div className="mt-3">{accountSelector}</div>
          </div>
        </section>
      ) : (
        <EmptyState
          text={loading ? 'Carregando…' : 'Você ainda não tem uma conta.'}
          action={
            canWrite &&
            !loading && (
              <button onClick={createAccount} disabled={busy} className={btnPrimary}>
                <Plus size={14} className="mr-1 inline" /> Criar conta corrente
              </button>
            )
          }
        />
      )}

      <section>
        <div className="grid grid-cols-3 gap-3">
          {[
            { label: 'Pix', Icon: Zap, fn: () => goPay('pix') },
            { label: 'Pagar conta', Icon: Barcode, fn: () => goPay('boleto') },
            { label: 'Agendar', Icon: CalendarClock, fn: () => onNavigate('agenda') },
            { label: 'Extrato', Icon: ReceiptText, fn: () => onNavigate('extrato') },
            { label: 'Pontos', Icon: Star, fn: () => onNavigate('pontos') },
            { label: 'Produtos', Icon: Package, fn: () => onNavigate('produtos') },
          ].map(({ label, Icon, fn }) => (
            <button
              key={label}
              onClick={fn}
              className="flex flex-col items-center gap-2 rounded-xl border border-ink-700 bg-ink-900 py-4 transition-colors hover:border-ink-600 hover:bg-ink-850"
            >
              <span className="grid size-9 place-items-center rounded-full bg-acc-400/10 text-acc-400">
                <Icon size={17} strokeWidth={1.75} />
              </span>
              <span className="text-xs text-fg-300">{label}</span>
            </button>
          ))}
        </div>
      </section>

      <section className="grid gap-3 sm:grid-cols-2">
        <button
          onClick={() => onNavigate('pontos')}
          className={`${card} flex items-center gap-3 p-4 text-left transition-colors hover:border-ink-600`}
        >
          <span className="grid size-10 place-items-center rounded-full bg-acc-400/10 text-acc-400">
            <Star size={18} />
          </span>
          <div className="min-w-0">
            <p className="text-xs text-fg-500">Pontos</p>
            <p className="font-mono text-lg font-semibold">
              {points ? fmtPts(points.balance) : '—'}
            </p>
          </div>
        </button>
        <button
          onClick={() => onNavigate('produtos')}
          className={`${card} flex items-center gap-3 p-4 text-left transition-colors hover:border-ink-600`}
        >
          <span className="grid size-10 place-items-center rounded-full bg-info-400/10 text-info-400">
            <ShieldCheck size={18} />
          </span>
          <div className="min-w-0">
            <p className="text-xs text-fg-500">Produtos ativos</p>
            <p className="font-mono text-lg font-semibold">{activeContracts.length}</p>
          </div>
        </button>
      </section>

      <section className={card}>
        <div className="flex items-center justify-between border-b border-ink-700 px-4 py-3">
          <h2 className="text-sm font-medium">Últimos lançamentos</h2>
          <button onClick={() => onNavigate('extrato')} className="text-xs text-acc-400 hover:text-acc-300">
            Ver extrato
          </button>
        </div>
        {sortedEntries.length === 0 ? (
          <p className="px-4 py-8 text-center text-sm text-fg-600">
            {loading ? 'Carregando…' : 'Nenhum lançamento ainda.'}
          </p>
        ) : (
          <ul className="divide-y divide-ink-700/70">{sortedEntries.slice(0, 5).map(entryRow)}</ul>
        )}
      </section>
    </>
  )

  const extratoView = (
    <>
      <div className="flex items-center justify-between gap-3">
        <SectionTitle title="Extrato" hint="Ledger imutável — créditos e débitos da conta." />
        {accountSelector}
      </div>

      {canWrite && account && (
        <form onSubmit={submitEntry} className={`${card} grid gap-3 p-4 sm:grid-cols-4`}>
          <Select
            label="Tipo"
            value={entryForm.direction}
            onChange={(e) => setEntryForm({ ...entryForm, direction: e.target.value })}
            options={[
              { value: 'credit', label: 'Crédito (depósito)' },
              { value: 'debit', label: 'Débito' },
            ]}
          />
          <Field
            label="Valor (R$)"
            inputMode="decimal"
            placeholder="0,00"
            value={entryForm.amount}
            onChange={(e) => setEntryForm({ ...entryForm, amount: e.target.value })}
            required
          />
          <Field
            label="Descrição"
            placeholder="Ex.: depósito em espécie"
            value={entryForm.reference}
            onChange={(e) => setEntryForm({ ...entryForm, reference: e.target.value })}
          />
          <div className="flex items-end">
            <button disabled={busy} className={btnPrimary}>
              Lançar
            </button>
          </div>
        </form>
      )}

      <div className="flex gap-1.5">
        {(
          [
            ['all', 'Todos'],
            ['credit', 'Créditos'],
            ['debit', 'Débitos'],
          ] as const
        ).map(([v, label]) => (
          <button
            key={v}
            onClick={() => setEntryFilter(v)}
            className={`rounded-full border px-3 py-1 text-xs transition-colors ${
              entryFilter === v
                ? 'border-acc-400/50 bg-acc-400/10 text-acc-300'
                : 'border-ink-600 text-fg-500 hover:bg-ink-800'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {!account ? (
        <EmptyState text="Nenhuma conta para exibir lançamentos." />
      ) : visibleEntries.length === 0 ? (
        <EmptyState
          text={loading ? 'Carregando…' : 'Nenhum lançamento neste filtro.'}
          action={
            canWrite && (
              <button onClick={() => goPay('pix')} className={btnGhost}>
                Fazer um Pix
              </button>
            )
          }
        />
      ) : (
        <section className={card}>
          <ul className="divide-y divide-ink-700/70">{visibleEntries.map(entryRow)}</ul>
        </section>
      )}
    </>
  )

  const pagarView = (
    <>
      <SectionTitle title="Pagar" hint="Pix, boleto ou cartão — tudo em sandbox, nada é cobrado de verdade." />

      {canWrite ? (
        <form onSubmit={submitPayment} className={`${card} space-y-4 p-4`}>
          <div className="grid grid-cols-3 gap-2">
            {(['pix', 'boleto', 'card'] as const).map((m) => {
              const { label, Icon } = methodMeta[m]
              const active = payForm.method === m
              return (
                <button
                  type="button"
                  key={m}
                  onClick={() => setPayForm({ ...payForm, method: m })}
                  className={`flex items-center justify-center gap-2 rounded-lg border py-2.5 text-sm transition-colors ${
                    active
                      ? 'border-acc-400/60 bg-acc-400/10 text-acc-300'
                      : 'border-ink-600 text-fg-500 hover:bg-ink-800'
                  }`}
                >
                  <Icon size={15} /> {label}
                </button>
              )
            })}
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field
              label="Valor (R$)"
              inputMode="decimal"
              placeholder="0,00"
              value={payForm.amount}
              onChange={(e) => setPayForm({ ...payForm, amount: e.target.value })}
              required
            />
            <Field
              label="Identificador (opcional)"
              placeholder="Ex.: conta de luz"
              value={payForm.externalId}
              onChange={(e) => setPayForm({ ...payForm, externalId: e.target.value })}
            />
          </div>
          <button disabled={busy} className={btnPrimary}>
            <Send size={14} className="mr-1.5 inline" /> Pagar
          </button>
        </form>
      ) : (
        <p className="text-sm text-fg-600">Modo leitura — pagamentos desabilitados nesta sessão.</p>
      )}

      <section>
        <h3 className="mb-2 text-sm font-medium text-fg-300">Pagamentos recentes</h3>
        {sortedPayments.length === 0 ? (
          <EmptyState text={loading ? 'Carregando…' : 'Nenhum pagamento ainda.'} />
        ) : (
          <div className={card}>
            <ul className="divide-y divide-ink-700/70">
              {sortedPayments.map((p) => {
                const meta = methodMeta[p.method] ?? { label: p.method, Icon: Wallet }
                return (
                  <li key={p.id} className="flex items-center gap-3 px-4 py-3">
                    <span className="grid size-9 shrink-0 place-items-center rounded-full bg-info-400/10 text-info-400">
                      <meta.Icon size={16} />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm text-fg-100">
                        {meta.label}
                        {p.externalId ? ` · ${p.externalId}` : ''}
                      </p>
                      <p className="text-xs text-fg-600">{fmtDateTime(p.createdAt)}</p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <p className="font-mono text-sm text-fg-300">{fmtBRL(p.amountCents)}</p>
                      <StatusPill status={p.status} />
                    </div>
                  </li>
                )
              })}
            </ul>
          </div>
        )}
      </section>
    </>
  )

  const agendaView = (
    <>
      <SectionTitle title="Agenda" hint="Pagamentos futuros e débitos automáticos mensais." />

      <section className="space-y-3">
        <h3 className="flex items-center gap-2 text-sm font-medium text-fg-300">
          <CalendarClock size={15} className="text-acc-400" /> Pagamentos agendados
        </h3>
        {canWrite && (
          <form onSubmit={submitScheduled} className={`${card} grid gap-3 p-4 sm:grid-cols-3`}>
            <Field
              label="Beneficiário"
              placeholder="Ex.: Imobiliária"
              value={schedForm.beneficiary}
              onChange={(e) => setSchedForm({ ...schedForm, beneficiary: e.target.value })}
              required
            />
            <Field
              label="Valor (R$)"
              inputMode="decimal"
              placeholder="0,00"
              value={schedForm.amount}
              onChange={(e) => setSchedForm({ ...schedForm, amount: e.target.value })}
              required
            />
            <Field
              label="Data"
              type="date"
              value={schedForm.date}
              onChange={(e) => setSchedForm({ ...schedForm, date: e.target.value })}
              required
            />
            <div className="sm:col-span-3">
              <button disabled={busy || !account} className={btnPrimary}>
                Agendar débito
              </button>
              {!account && (
                <span className="ml-2 text-xs text-fg-600">Crie uma conta na tela Início.</span>
              )}
            </div>
          </form>
        )}
        {scheduled.length === 0 ? (
          <EmptyState text={loading ? 'Carregando…' : 'Nenhum pagamento agendado.'} />
        ) : (
          <div className={card}>
            <ul className="divide-y divide-ink-700/70">
              {[...scheduled]
                .sort((a, b) => a.scheduledFor.localeCompare(b.scheduledFor))
                .map((s) => (
                  <li key={s.id} className="flex items-center gap-3 px-4 py-3">
                    <span className="grid size-9 shrink-0 place-items-center rounded-full bg-info-400/10 text-info-400">
                      <CalendarClock size={16} />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm text-fg-100">{s.beneficiary}</p>
                      <p className="text-xs text-fg-600">{fmtDate(s.scheduledFor)}</p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <p className="font-mono text-sm text-fg-300">{fmtBRL(s.amountCents)}</p>
                      <StatusPill status={s.status} />
                    </div>
                  </li>
                ))}
            </ul>
          </div>
        )}
      </section>

      <section className="space-y-3">
        <h3 className="flex items-center gap-2 text-sm font-medium text-fg-300">
          <Repeat size={15} className="text-acc-400" /> Débitos automáticos
        </h3>
        {canWrite && (
          <form onSubmit={submitDebit} className={`${card} grid gap-3 p-4 sm:grid-cols-3`}>
            <Field
              label="Valor (R$)"
              inputMode="decimal"
              placeholder="0,00"
              value={debitForm.amount}
              onChange={(e) => setDebitForm({ ...debitForm, amount: e.target.value })}
              required
            />
            <Field
              label="Dia do mês (1–28)"
              type="number"
              min={1}
              max={28}
              value={debitForm.day}
              onChange={(e) => setDebitForm({ ...debitForm, day: e.target.value })}
              required
            />
            <Select
              label="Plano (opcional)"
              value={debitForm.planId}
              onChange={(e) => setDebitForm({ ...debitForm, planId: e.target.value })}
              options={[
                { value: '', label: 'Nenhum' },
                ...plans
                  .filter((p) => p.active)
                  .map((p) => ({ value: p.id, label: `${p.name} (${fmtBRL(p.monthlyCents)}/mês)` })),
              ]}
            />
            <div className="sm:col-span-3">
              <button disabled={busy || !personId} className={btnPrimary}>
                Cadastrar débito
              </button>
            </div>
          </form>
        )}
        {debits.length === 0 ? (
          <EmptyState text={loading ? 'Carregando…' : 'Nenhum débito automático cadastrado.'} />
        ) : (
          <div className={card}>
            <ul className="divide-y divide-ink-700/70">
              {debits.map((d) => (
                <li key={d.id} className="flex items-center gap-3 px-4 py-3">
                  <span className="grid size-9 shrink-0 place-items-center rounded-full bg-warn-400/10 text-warn-400">
                    <Repeat size={16} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm text-fg-100">
                      {planName(d.planId) ?? 'Débito recorrente'}
                      {personName(d.personId) ? ` · ${personName(d.personId)}` : ''}
                    </p>
                    <p className="text-xs text-fg-600">
                      Todo dia {d.dayOfMonth}
                      {d.nextRun ? ` · próximo: ${fmtDate(d.nextRun)}` : ''}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <p className="font-mono text-sm text-fg-300">{fmtBRL(d.amountCents)}</p>
                    <StatusPill status={d.status} />
                  </div>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
    </>
  )

  const pontosView = (
    <>
      <SectionTitle title="Pontos" hint="Programa de fidelidade — ganhe e troque por ofertas de parceiros." />

      <section className="relative overflow-hidden rounded-2xl border border-ink-700 bg-gradient-to-br from-acc-950 via-ink-900 to-ink-950 p-5">
        <div className="pointer-events-none absolute -right-16 -top-16 size-48 rounded-full bg-acc-400/10 blur-3xl" />
        <div className="relative flex items-center gap-4">
          <span className="grid size-12 place-items-center rounded-full bg-acc-400/10 text-acc-400">
            <Star size={22} />
          </span>
          <div>
            <p className="text-xs font-medium uppercase tracking-wider text-fg-500">Seus pontos</p>
            <p className="font-mono text-3xl font-semibold tracking-tight">
              {points ? points.balance.toLocaleString('pt-BR') : '—'}
            </p>
          </div>
        </div>
      </section>

      {canWrite && (
        <form onSubmit={submitPoints} className={`${card} grid gap-3 p-4 sm:grid-cols-4`}>
          <Select
            label="Movimento"
            value={pointsForm.direction}
            onChange={(e) => setPointsForm({ ...pointsForm, direction: e.target.value })}
            options={[
              { value: 'earn', label: 'Ganhar' },
              { value: 'redeem', label: 'Resgatar' },
            ]}
          />
          <Field
            label="Pontos"
            type="number"
            min={1}
            step={1}
            value={pointsForm.points}
            onChange={(e) => setPointsForm({ ...pointsForm, points: e.target.value })}
            required
          />
          <Field
            label="Motivo"
            placeholder="Ex.: campanha de boas-vindas"
            value={pointsForm.reason}
            onChange={(e) => setPointsForm({ ...pointsForm, reason: e.target.value })}
          />
          <div className="flex items-end">
            <button disabled={busy || !personId} className={btnPrimary}>
              Movimentar
            </button>
          </div>
        </form>
      )}

      <section className="space-y-3">
        <h3 className="flex items-center gap-2 text-sm font-medium text-fg-300">
          <Gift size={15} className="text-acc-400" /> Marketplace de ofertas
        </h3>
        {offers.length === 0 ? (
          <EmptyState text={loading ? 'Carregando…' : 'Nenhuma oferta disponível no momento.'} />
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            {offers.map((o) => (
              <div key={o.id} className={`${card} flex flex-col p-4`}>
                <div className="flex items-start justify-between gap-2">
                  <p className="text-sm font-medium text-fg-100">{o.title}</p>
                  {!o.available && <Pill tone="mute">indisponível</Pill>}
                </div>
                <p className="mt-0.5 text-xs text-fg-600">
                  {o.partnerName} · {o.category}
                </p>
                <div className="mt-3 flex items-center justify-between">
                  <p className="font-mono text-sm text-acc-300">
                    {o.pointsCost != null
                      ? fmtPts(o.pointsCost)
                      : o.priceCents != null
                        ? fmtBRL(o.priceCents)
                        : '—'}
                  </p>
                  {canWrite && (
                    <button
                      onClick={() => redeemOffer(o)}
                      disabled={busy || !o.available || !personId}
                      className={btnGhost}
                    >
                      Tenho interesse
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
        <p className="text-xs text-fg-600">
          "Tenho interesse" registra um consentimento LGPD (origem: superapp) — não debita pontos.
        </p>
      </section>
    </>
  )

  const produtosView = (
    <>
      <SectionTitle title="Produtos" hint="Seguros, capitalização e crédito — simulação e contratação sandbox." />

      <form onSubmit={submitQuote} className={`${card} grid gap-3 p-4 sm:grid-cols-3`}>
        <Select
          label="Produto"
          value={quoteForm.kind}
          onChange={(e) => {
            setQuoteForm({ ...quoteForm, kind: e.target.value })
            setQuote(null)
          }}
          options={[
            { value: 'insurance', label: 'Seguro' },
            { value: 'capitalization', label: 'Capitalização' },
            { value: 'credit', label: 'Crédito' },
          ]}
        />
        <Field
          label="Valor (R$)"
          inputMode="decimal"
          placeholder="0,00"
          value={quoteForm.amount}
          onChange={(e) => setQuoteForm({ ...quoteForm, amount: e.target.value })}
          required
        />
        <div className="flex items-end">
          <button disabled={busy} className={btnPrimary}>
            Simular
          </button>
        </div>
      </form>

      {quote && (
        <section className="rounded-xl border border-acc-400/30 bg-acc-400/5 p-4">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-medium">{productKind[quote.kind] ?? quote.kind}</h3>
            <Pill tone="warn">sandbox</Pill>
          </div>
          <dl className="mt-3 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
            <div>
              <dt className="text-xs text-fg-600">Valor base</dt>
              <dd className="font-mono text-fg-100">{fmtBRL(quote.amountCents)}</dd>
            </div>
            <div>
              <dt className="text-xs text-fg-600">Taxa</dt>
              <dd className="font-mono text-fg-100">{(quote.feeBps / 100).toFixed(2)}%</dd>
            </div>
            <div>
              <dt className="text-xs text-fg-600">Prêmio/parcela</dt>
              <dd className="font-mono font-medium text-acc-300">{fmtBRL(quote.premiumCents)}</dd>
            </div>
            <div>
              <dt className="text-xs text-fg-600">Referência</dt>
              <dd className="truncate font-mono text-xs text-fg-500">{quote.reference}</dd>
            </div>
          </dl>
          {canWrite && (
            <button onClick={hireContract} disabled={busy || !personId} className={`${btnPrimary} mt-4`}>
              Contratar
            </button>
          )}
        </section>
      )}

      <section className="space-y-3">
        <h3 className="text-sm font-medium text-fg-300">Meus contratos</h3>
        {contracts.length === 0 ? (
          <EmptyState text={loading ? 'Carregando…' : 'Nenhum contrato ainda — faça uma simulação acima.'} />
        ) : (
          <div className={card}>
            <ul className="divide-y divide-ink-700/70">
              {[...contracts]
                .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
                .map((c) => (
                  <li key={c.id} className="flex items-center gap-3 px-4 py-3">
                    <span className="grid size-9 shrink-0 place-items-center rounded-full bg-info-400/10 text-info-400">
                      <ShieldCheck size={16} />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm text-fg-100">
                        {productKind[c.kind] ?? c.kind}
                        {c.personId && personName(c.personId) ? ` · ${personName(c.personId)}` : ''}
                      </p>
                      <p className="text-xs text-fg-600">
                        {c.premiumCents != null ? `${fmtBRL(c.premiumCents)} · ` : ''}
                        {fmtDate(c.createdAt)}
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <StatusPill status={c.status} />
                      {canWrite && c.status !== 'cancelled' && (
                        <button onClick={() => cancelContract(c.id)} disabled={busy} className={btnGhost}>
                          Cancelar
                        </button>
                      )}
                    </div>
                  </li>
                ))}
            </ul>
          </div>
        )}
      </section>
    </>
  )

  return (
    <div className="mx-auto w-full max-w-2xl space-y-5">
      <div className="flex items-center justify-between gap-3">
        <Pill tone="warn">sandbox · case de estudo</Pill>
        <div className="flex items-center gap-2">
          {persons.length > 1 && (
            <select
              value={personId}
              onChange={(e) => setPersonId(e.target.value)}
              className="rounded-lg border border-ink-600 bg-ink-900 px-2 py-1.5 text-xs text-fg-300 outline-none focus:border-acc-400/70"
              aria-label="Titular"
            >
              {persons.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          )}
          <button
            onClick={() => void load()}
            disabled={loading}
            className="rounded-lg border border-ink-600 p-1.5 text-fg-500 transition-colors hover:bg-ink-800 hover:text-fg-300 disabled:opacity-50"
            aria-label="Atualizar dados"
          >
            <RefreshCw size={14} className={loading ? 'animate-spin' : undefined} />
          </button>
        </div>
      </div>

      {error && (
        <p className="rounded-lg border border-bad-400/30 bg-bad-400/10 px-4 py-2 text-sm text-bad-400">
          {error}
        </p>
      )}
      {notice && (
        <p className="rounded-lg border border-ok-400/30 bg-ok-400/10 px-4 py-2 text-sm text-ok-400">
          {notice}
        </p>
      )}
      {!canWrite && (
        <p className="text-xs text-fg-600">
          Sessão em modo leitura — operações de escrita desabilitadas.
        </p>
      )}

      {view === 'home' && homeView}
      {view === 'extrato' && extratoView}
      {view === 'pagar' && pagarView}
      {view === 'agenda' && agendaView}
      {view === 'pontos' && pontosView}
      {view === 'produtos' && produtosView}
    </div>
  )
}
