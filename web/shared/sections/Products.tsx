import { useCallback, useEffect, useState } from 'react'
import { api, type Offer, type Plan } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

export function Products({ canWrite, canWritePlans }: { canWrite: boolean; canWritePlans: boolean }) {
  const [plans, setPlans] = useState<Plan[]>([])
  const [offers, setOffers] = useState<Offer[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [planForm, setPlanForm] = useState({ name: '', description: '', monthlyCents: '' })
  const [offerForm, setOfferForm] = useState({
    partnerName: '', title: '', category: '', pointsCost: '', priceCents: '', available: true,
  })
  const [debitForm, setDebitForm] = useState({ personId: '', planId: '', amountCents: '', dayOfMonth: '5' })

  const load = useCallback(async () => {
    const [p, m] = await Promise.allSettled([
      api<{ plans: Plan[] }>('/api/v1/plans'),
      api<{ offers: Offer[] }>('/api/v1/marketplace'),
    ])
    if (p.status === 'fulfilled') setPlans(p.value.plans ?? [])
    if (m.status === 'fulfilled') setOffers(m.value.offers ?? [])
    const failed = [p, m].find((r) => r.status === 'rejected')
    if (failed && failed.status === 'rejected') {
      setError(failed.reason instanceof Error ? failed.reason.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const createPlan = async (e: React.FormEvent) => {
    e.preventDefault()
    setNotice(null)
    try {
      await api('/api/v1/plans', {
        method: 'POST',
        body: JSON.stringify({
          name: planForm.name,
          description: planForm.description,
          monthlyCents: Number(planForm.monthlyCents),
        }),
      })
      setPlanForm({ name: '', description: '', monthlyCents: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar plano')
    }
  }

  const upsertOffer = async (e: React.FormEvent) => {
    e.preventDefault()
    setNotice(null)
    try {
      await api('/api/v1/marketplace', {
        method: 'POST',
        body: JSON.stringify({
          partnerName: offerForm.partnerName,
          title: offerForm.title,
          category: offerForm.category,
          pointsCost: offerForm.pointsCost ? Number(offerForm.pointsCost) : null,
          priceCents: offerForm.priceCents ? Number(offerForm.priceCents) : null,
          available: offerForm.available,
        }),
      })
      setOfferForm({ partnerName: '', title: '', category: '', pointsCost: '', priceCents: '', available: true })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao salvar oferta')
    }
  }

  const createDebit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const res = await api<{ status: string; note?: string }>('/api/v1/recurring-debits', {
        method: 'POST',
        body: JSON.stringify({
          personId: debitForm.personId,
          planId: debitForm.planId || undefined,
          amountCents: Number(debitForm.amountCents),
          dayOfMonth: Number(debitForm.dayOfMonth),
        }),
      })
      setNotice(res.note ?? 'Débito recorrente registrado.')
      setDebitForm({ personId: '', planId: '', amountCents: '', dayOfMonth: '5' })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao registrar débito recorrente')
    }
  }

  return (
    <div className="space-y-8">
      <p className="rounded-lg border border-amber-800 bg-amber-950/40 px-4 py-2 text-sm text-amber-300">
        Produtos e cobranças recorrentes em sandbox — nenhuma cobrança real é executada.
      </p>
      {error && <p className="text-sm text-red-400">{error}</p>}
      {notice && <p className="text-sm text-emerald-400">{notice}</p>}

      <section>
        <h2 className="text-lg font-medium">Planos</h2>
        {canWritePlans && (
          <form onSubmit={createPlan}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
            <Field label="Nome" value={planForm.name}
              onChange={(e) => setPlanForm({ ...planForm, name: e.target.value })} required />
            <Field label="Descrição" value={planForm.description}
              onChange={(e) => setPlanForm({ ...planForm, description: e.target.value })} />
            <Field label="Mensalidade (centavos)" type="number" min={0} value={planForm.monthlyCents}
              onChange={(e) => setPlanForm({ ...planForm, monthlyCents: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar plano</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Nome', 'Descrição', 'Mensalidade', 'Status']}
            rows={plans.map((p) => [p.name, p.description ?? '—', fmtBRL(p.monthlyCents), p.active ? 'ativo' : 'inativo'])}
            empty="Nenhum plano." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Débitos recorrentes</h2>
        {canWritePlans ? (
          <form onSubmit={createDebit}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Field label="ID da pessoa" value={debitForm.personId}
              onChange={(e) => setDebitForm({ ...debitForm, personId: e.target.value })} required />
            <Select label="Plano (opcional)" value={debitForm.planId}
              onChange={(e) => setDebitForm({ ...debitForm, planId: e.target.value })}
              options={[{ value: '', label: 'Sem plano' }, ...plans.map((p) => ({ value: p.id, label: p.name }))]} />
            <Field label="Valor (centavos)" type="number" min={1} value={debitForm.amountCents}
              onChange={(e) => setDebitForm({ ...debitForm, amountCents: e.target.value })} required />
            <Field label="Dia do mês (1-28)" type="number" min={1} max={28} value={debitForm.dayOfMonth}
              onChange={(e) => setDebitForm({ ...debitForm, dayOfMonth: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Registrar</button>
            </div>
          </form>
        ) : (
          <p className="mt-4 text-sm text-slate-500">Somente leitura.</p>
        )}
      </section>

      <section>
        <h2 className="text-lg font-medium">Marketplace</h2>
        {canWrite && (
          <form onSubmit={upsertOffer}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-6">
            <Field label="Parceiro" value={offerForm.partnerName}
              onChange={(e) => setOfferForm({ ...offerForm, partnerName: e.target.value })} required />
            <Field label="Título" value={offerForm.title}
              onChange={(e) => setOfferForm({ ...offerForm, title: e.target.value })} required />
            <Field label="Categoria" value={offerForm.category}
              onChange={(e) => setOfferForm({ ...offerForm, category: e.target.value })} required />
            <Field label="Custo em pontos" type="number" min={0} value={offerForm.pointsCost}
              onChange={(e) => setOfferForm({ ...offerForm, pointsCost: e.target.value })} />
            <Field label="Preço (centavos)" type="number" min={0} value={offerForm.priceCents}
              onChange={(e) => setOfferForm({ ...offerForm, priceCents: e.target.value })} />
            <label className="flex items-end gap-2 pb-2 text-sm">
              <input type="checkbox" checked={offerForm.available}
                onChange={(e) => setOfferForm({ ...offerForm, available: e.target.checked })}
                className="h-4 w-4 accent-emerald-600" />
              <span className="text-slate-300">Disponível</span>
            </label>
            <div className="flex items-end sm:col-span-2 lg:col-span-6">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Salvar oferta</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {offers.map((o) => (
            <div key={o.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{o.title}</span>
                <span className="ml-3 text-slate-400">{o.partnerName}</span>
                <span className="ml-3 rounded bg-slate-800 px-2 py-0.5 text-xs">{o.category}</span>
              </div>
              <div className="flex items-center gap-3">
                {o.pointsCost != null && <span className="text-xs text-slate-400">{o.pointsCost} pts</span>}
                {o.priceCents != null && <span className="text-xs text-slate-400">{fmtBRL(o.priceCents)}</span>}
                <span className={`rounded px-2 py-0.5 text-xs ${o.available ? 'bg-emerald-900/60 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
                  {o.available ? 'disponível' : 'indisponível'}
                </span>
              </div>
            </div>
          ))}
          {offers.length === 0 && <p className="text-sm text-slate-500">Nenhuma oferta.</p>}
        </div>
      </section>
    </div>
  )
}
