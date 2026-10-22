import { useCallback, useEffect, useState } from 'react'
import {
  api,
  type Anticipation,
  type Capture,
  type CatalogItem,
  type Offer,
  type OfferConsent,
  type PaymentLink,
  type Person,
  type Receivable,
  type ScheduledPayment,
  type Ticket,
  type WalletAccount,
} from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

const checkoutUrl = (token: string) => `/api/v1/pay/${token}`

// Conteúdo estático de demonstração — não reflete dados reais da plataforma.
const faqItems = [
  {
    q: 'Como recebo uma cobrança via Pix?',
    a: 'Gere um link de pagamento na seção Pix/Cobrança e compartilhe a URL com o pagador. O checkout é público e cria um pagamento em sandbox.',
  },
  {
    q: 'Onde vejo meus recebíveis e antecipações?',
    a: 'Na seção "Minhas capturas e recebíveis" desta tela. Antecipações são sempre simuladas neste ambiente.',
  },
  {
    q: 'Como funcionam os agendamentos?',
    a: 'Em "Pagamentos agendados" você programa débitos futuros na sua carteira. Nenhuma movimentação real é executada.',
  },
  {
    q: 'Como falo com o suporte?',
    a: 'Abra um chamado na seção Suporte informando assunto e mensagem. Acompanhe o status na própria lista.',
  },
]

export function Superapp({ canWrite }: { canWrite: boolean }) {
  const [catalog, setCatalog] = useState<CatalogItem[]>([])
  const [scheduled, setScheduled] = useState<ScheduledPayment[]>([])
  const [tickets, setTickets] = useState<Ticket[]>([])
  const [accounts, setAccounts] = useState<WalletAccount[]>([])
  const [captures, setCaptures] = useState<Capture[]>([])
  const [receivables, setReceivables] = useState<Receivable[]>([])
  const [anticipations, setAnticipations] = useState<Anticipation[]>([])
  const [capturesUnavailable, setCapturesUnavailable] = useState(false)
  const [personFilter, setPersonFilter] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [schedForm, setSchedForm] = useState({ accountId: '', beneficiary: '', amountCents: '', scheduledFor: '' })
  const [ticketForm, setTicketForm] = useState({ subject: '', message: '' })
  const [links, setLinks] = useState<PaymentLink[]>([])
  const [lastLink, setLastLink] = useState<PaymentLink | null>(null)
  const [linkForm, setLinkForm] = useState({ amountCents: '', description: '' })
  const [offers, setOffers] = useState<Offer[]>([])
  const [persons, setPersons] = useState<Person[]>([])
  const [consents, setConsents] = useState<OfferConsent[]>([])
  const [consentForm, setConsentForm] = useState({ offerId: '', personId: '', source: 'app', granted: true })

  const loadCaptures = useCallback(async (personId: string) => {
    try {
      const q = personId ? `?personId=${encodeURIComponent(personId)}` : ''
      const data = await api<{ captures: Capture[] }>(`/api/v1/captures${q}`)
      setCaptures(data.captures ?? [])
      setCapturesUnavailable(false)
    } catch {
      setCaptures([])
      setCapturesUnavailable(true)
    }
  }, [])

  const load = useCallback(async () => {
    try {
      const [c, s, t, w] = await Promise.all([
        api<{ catalog: CatalogItem[] }>('/api/v1/catalog'),
        api<{ scheduled: ScheduledPayment[] }>('/api/v1/scheduled-payments'),
        api<{ tickets: Ticket[] }>('/api/v1/support/tickets'),
        api<{ accounts: WalletAccount[] }>('/api/v1/wallet/accounts'),
      ])
      setCatalog(c.catalog ?? [])
      setScheduled(s.scheduled ?? [])
      setTickets(t.tickets ?? [])
      setAccounts(w.accounts ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
    // Financial and auxiliary views tolerate partial failures while
    // endpoints roll out.
    const [rec, ant, ln, off, per, con] = await Promise.allSettled([
      api<{ receivables: Receivable[] }>('/api/v1/receivables'),
      api<{ anticipations: Anticipation[] }>('/api/v1/anticipations'),
      api<{ links: PaymentLink[] }>('/api/v1/payment-links'),
      api<{ offers: Offer[] }>('/api/v1/marketplace'),
      api<{ persons: Person[] }>('/api/v1/persons'),
      api<{ consents: OfferConsent[] }>('/api/v1/marketplace/consents'),
    ])
    if (rec.status === 'fulfilled') setReceivables(rec.value.receivables ?? [])
    if (ant.status === 'fulfilled') setAnticipations(ant.value.anticipations ?? [])
    if (ln.status === 'fulfilled') setLinks(ln.value.links ?? [])
    if (off.status === 'fulfilled') setOffers(off.value.offers ?? [])
    if (per.status === 'fulfilled') setPersons(per.value.persons ?? [])
    if (con.status === 'fulfilled') setConsents(con.value.consents ?? [])
    void loadCaptures('')
  }, [loadCaptures])

  useEffect(() => { load() }, [load])

  const schedule = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/scheduled-payments', {
        method: 'POST',
        body: JSON.stringify({ ...schedForm, amountCents: Number(schedForm.amountCents) }),
      })
      setSchedForm({ accountId: '', beneficiary: '', amountCents: '', scheduledFor: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao agendar')
    }
  }

  const openTicket = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/support/tickets', { method: 'POST', body: JSON.stringify(ticketForm) })
      setTicketForm({ subject: '', message: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao abrir chamado')
    }
  }

  const createLink = async (e: React.FormEvent) => {
    e.preventDefault()
    setNotice(null)
    try {
      const res = await api<{ link: PaymentLink }>('/api/v1/payment-links', {
        method: 'POST',
        body: JSON.stringify({
          kind: 'static',
          amountCents: Number(linkForm.amountCents),
          currency: 'BRL',
          description: linkForm.description,
        }),
      })
      setLastLink(res.link)
      setNotice('Link de pagamento criado (sandbox). Compartilhe a URL de checkout abaixo.')
      setLinkForm({ amountCents: '', description: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar link de pagamento')
    }
  }

  const saveConsent = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/marketplace/consents', {
        method: 'POST',
        body: JSON.stringify({
          offerId: consentForm.offerId,
          personId: consentForm.personId,
          source: consentForm.source,
          granted: consentForm.granted,
        }),
      })
      setConsentForm({ offerId: '', personId: '', source: 'app', granted: true })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao registrar consentimento')
    }
  }

  const offerTitle = (id: string) => offers.find((o) => o.id === id)?.title ?? id.slice(0, 8)

  return (
    <div className="space-y-8">
      <p className="rounded-lg border border-amber-800 bg-amber-950/40 px-4 py-2 text-sm text-amber-300">
        Experiência do cliente — operações bancárias e de pagamento em sandbox.
      </p>
      {error && <p className="text-sm text-red-400">{error}</p>}
      {notice && <p className="text-sm text-emerald-400">{notice}</p>}

      <section>
        <h2 className="text-lg font-medium">Catálogo de serviços</h2>
        <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {catalog.map((item) => (
            <div key={item.id} className="rounded-xl border border-slate-800 bg-slate-900/50 p-4">
              <div className="flex items-center justify-between">
                <span className="font-medium">{item.name}</span>
                <span className="rounded bg-amber-900/60 px-2 py-0.5 text-xs text-amber-300">sandbox</span>
              </div>
              <p className="mt-1 text-xs text-slate-500">{item.category}</p>
              {item.description && <p className="mt-2 text-sm text-slate-400">{item.description}</p>}
            </div>
          ))}
          {catalog.length === 0 && <p className="text-sm text-slate-500">Catálogo vazio.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Pagamentos agendados</h2>
        {canWrite && (
          <form onSubmit={schedule}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Select label="Conta" value={schedForm.accountId} onChange={(e) => setSchedForm({ ...schedForm, accountId: e.target.value })}
              options={accounts.map((a) => ({ value: a.id, label: `${a.kind} (${fmtBRL(a.balanceCents)})` }))} />
            <Field label="Beneficiário" value={schedForm.beneficiary}
              onChange={(e) => setSchedForm({ ...schedForm, beneficiary: e.target.value })} required />
            <Field label="Valor (centavos)" type="number" min={1} value={schedForm.amountCents}
              onChange={(e) => setSchedForm({ ...schedForm, amountCents: e.target.value })} required />
            <Field label="Data" type="date" value={schedForm.scheduledFor}
              onChange={(e) => setSchedForm({ ...schedForm, scheduledFor: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Agendar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Beneficiário', 'Valor', 'Data', 'Status']}
            rows={scheduled.map((s) => [s.beneficiary, fmtBRL(s.amountCents), s.scheduledFor, s.status])}
            empty="Nenhum agendamento." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Pix / Cobrança (sandbox)</h2>
        {canWrite && (
          <form onSubmit={createLink}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Valor (centavos)" type="number" min={1} value={linkForm.amountCents}
              onChange={(e) => setLinkForm({ ...linkForm, amountCents: e.target.value })} required />
            <Field label="Descrição" value={linkForm.description}
              onChange={(e) => setLinkForm({ ...linkForm, description: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
                Gerar link
              </button>
            </div>
          </form>
        )}
        {lastLink && (
          <div className="mt-4 rounded-xl border border-emerald-800 bg-emerald-950/30 p-4 text-sm">
            <p className="font-medium text-emerald-300">Link criado</p>
            <p className="mt-2 text-slate-300">
              URL de checkout: <code className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-xs">{checkoutUrl(lastLink.token)}</code>
            </p>
            <p className="mt-1 text-slate-400">
              Token: <code className="font-mono text-xs">{lastLink.token}</code>
            </p>
          </div>
        )}
        <div className="mt-4">
          <DataTable headers={['Descrição', 'Valor', 'Checkout', 'Usos', 'Status']}
            rows={links.map((l) => [
              l.description ?? '—',
              fmtBRL(l.amountCents),
              <code className="font-mono text-xs text-slate-400">{checkoutUrl(l.token)}</code>,
              `${l.uses ?? 0}${l.maxUses != null ? `/${l.maxUses}` : ''}`,
              <span className={`rounded px-2 py-0.5 text-xs ${l.active ? 'bg-emerald-900/60 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
                {l.active ? 'ativo' : 'revogado'}
              </span>,
            ])}
            empty="Nenhum link de pagamento." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Minhas capturas e recebíveis</h2>
        <form onSubmit={(e) => { e.preventDefault(); void loadCaptures(personFilter) }}
          className="mt-4 flex items-end gap-3">
          <div className="w-64">
            <Field label="Filtrar por pessoa (ID)" value={personFilter}
              onChange={(e) => setPersonFilter(e.target.value)} />
          </div>
          <button className="rounded-lg border border-slate-700 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">
            Filtrar
          </button>
        </form>
        {capturesUnavailable ? (
          <p className="mt-4 text-sm text-slate-500">Consulta de capturas indisponível no momento.</p>
        ) : (
          <div className="mt-4">
            <DataTable headers={['Método', 'Valor', 'Canal', 'Status', 'Ambiente', 'Criado em']}
              rows={captures.map((c) => [
                c.method ?? '—',
                c.amountCents != null ? fmtBRL(c.amountCents) : '—',
                c.channel ?? '—',
                c.status ?? '—',
                c.sandbox === false
                  ? '—'
                  : <span className="rounded bg-amber-900/60 px-2 py-0.5 text-xs text-amber-300">sandbox</span>,
                c.createdAt?.slice(0, 16) ?? '—',
              ])}
              empty="Nenhuma captura." />
          </div>
        )}
        <div className="mt-6">
          <h3 className="text-sm font-medium text-slate-300">Recebíveis</h3>
          <div className="mt-3">
            <DataTable headers={['Valor', 'Vencimento', 'Status', 'Criado em']}
              rows={receivables.map((r) => [
                fmtBRL(r.amountCents),
                r.dueDate.slice(0, 10),
                r.status,
                r.createdAt.slice(0, 16),
              ])}
              empty="Nenhum recebível." />
          </div>
        </div>
        <div className="mt-6">
          <h3 className="text-sm font-medium text-slate-300">Antecipações (simulação)</h3>
          <div className="mt-3">
            <DataTable headers={['Recebível', 'Solicitado', 'Taxa', 'Líquido', 'Status', 'Criado em']}
              rows={anticipations.map((a) => [
                a.receivableId.slice(0, 8),
                fmtBRL(a.requestedCents),
                `${(a.feeBps / 100).toFixed(2)}%`,
                fmtBRL(a.netCents),
                a.status,
                a.createdAt.slice(0, 16),
              ])}
              empty="Nenhuma antecipação simulada." />
          </div>
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Suporte</h2>
        {canWrite && (
          <form onSubmit={openTicket}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Assunto" value={ticketForm.subject}
              onChange={(e) => setTicketForm({ ...ticketForm, subject: e.target.value })} required />
            <Field label="Mensagem" value={ticketForm.message}
              onChange={(e) => setTicketForm({ ...ticketForm, message: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Abrir chamado</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Assunto', 'Status', 'Aberto em']}
            rows={tickets.map((t) => [t.subject, t.status, t.createdAt.slice(0, 16)])}
            empty="Nenhum chamado." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Preferências de marketing</h2>
        <p className="mt-1 text-sm text-slate-400">
          Consentimento por oferta do marketplace (rastreabilidade LGPD): origem e opt-in/opt-out.
        </p>
        {canWrite && (
          <form onSubmit={saveConsent}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Select label="Oferta" value={consentForm.offerId}
              onChange={(e) => setConsentForm({ ...consentForm, offerId: e.target.value })}
              options={[{ value: '', label: 'Selecione' }, ...offers.map((o) => ({ value: o.id, label: o.title }))]}
              required />
            {persons.length > 0 ? (
              <Select label="Pessoa" value={consentForm.personId}
                onChange={(e) => setConsentForm({ ...consentForm, personId: e.target.value })}
                options={[{ value: '', label: 'Selecione' }, ...persons.map((p) => ({ value: p.id, label: p.name }))]}
                required />
            ) : (
              <Field label="ID da pessoa" value={consentForm.personId}
                onChange={(e) => setConsentForm({ ...consentForm, personId: e.target.value })} required />
            )}
            <Select label="Origem" value={consentForm.source}
              onChange={(e) => setConsentForm({ ...consentForm, source: e.target.value })}
              options={[
                { value: 'app', label: 'App' },
                { value: 'web', label: 'Web' },
                { value: 'parceiro', label: 'Parceiro' },
              ]} />
            <label className="flex items-end gap-2 pb-2 text-sm">
              <input type="checkbox" checked={consentForm.granted}
                onChange={(e) => setConsentForm({ ...consentForm, granted: e.target.checked })}
                className="h-4 w-4 accent-emerald-600" />
              <span className="text-slate-300">Aceita receber comunicações</span>
            </label>
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
                Registrar
              </button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Oferta', 'Pessoa', 'Origem', 'Consentimento', 'Registrado em']}
            rows={consents.map((c) => [
              offerTitle(c.offerId),
              c.personId.slice(0, 8),
              c.source,
              <span className={`rounded px-2 py-0.5 text-xs ${c.granted ? 'bg-emerald-900/60 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
                {c.granted ? 'concedido' : 'revogado'}
              </span>,
              c.createdAt.slice(0, 16),
            ])}
            empty="Nenhum consentimento registrado." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">FAQ</h2>
        <p className="mt-1 rounded-lg border border-amber-800 bg-amber-950/40 px-4 py-2 text-xs text-amber-300">
          Conteúdo de demonstração — respostas estáticas de exemplo, sem vínculo com dados reais.
        </p>
        <div className="mt-4 space-y-3">
          {faqItems.map((item) => (
            <details key={item.q} className="rounded-xl border border-slate-800 bg-slate-900/50 p-4">
              <summary className="cursor-pointer text-sm font-medium text-slate-200">{item.q}</summary>
              <p className="mt-2 text-sm text-slate-400">{item.a}</p>
            </details>
          ))}
        </div>
      </section>
    </div>
  )
}
