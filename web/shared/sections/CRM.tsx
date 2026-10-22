import { useCallback, useEffect, useState } from 'react'
import { api, type Lead, type RegionalStats } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const stageOrder = ['prospect', 'contacted', 'proposal', 'negotiation', 'won']
const allStages = [...stageOrder, 'lost']

const stageLabels: Record<string, string> = {
  prospect: 'Prospecto',
  contacted: 'Contatado',
  proposal: 'Proposta',
  negotiation: 'Negociação',
  won: 'Ganho',
  lost: 'Perdido',
}

const nextStage = (stage: string): string | null => {
  const idx = stageOrder.indexOf(stage)
  return idx >= 0 && idx < stageOrder.length - 1 ? stageOrder[idx + 1] : null
}

// fmtWinRate accepts either a fraction (0–1) or an already-scaled percentage.
const fmtWinRate = (r: RegionalStats): string => {
  if (r.winRate == null || !Number.isFinite(r.winRate)) return '—'
  const pct = r.winRate <= 1 ? r.winRate * 100 : r.winRate
  return `${pct.toFixed(1)}%`
}

export function CRM({ canWrite }: { canWrite: boolean }) {
  const [leads, setLeads] = useState<Lead[]>([])
  const [regional, setRegional] = useState<RegionalStats[]>([])
  const [regionalUnavailable, setRegionalUnavailable] = useState(false)
  const [stageFilter, setStageFilter] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ name: '', region: '', notes: '' })

  const load = useCallback(async (stage = '') => {
    try {
      const q = stage ? `?stage=${encodeURIComponent(stage)}` : ''
      const data = await api<{ leads: Lead[] }>(`/api/v1/crm/leads${q}`)
      setLeads(data.leads ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  const loadRegional = useCallback(async () => {
    try {
      const data = await api<{ regions: RegionalStats[] }>('/api/v1/crm/regional')
      setRegional(data.regions ?? [])
      setRegionalUnavailable(false)
    } catch {
      setRegional([])
      setRegionalUnavailable(true)
    }
  }, [])

  useEffect(() => { load(); loadRegional() }, [load, loadRegional])

  const changeFilter = (stage: string) => {
    setStageFilter(stage)
    void load(stage)
  }

  const createLead = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/crm/leads', { method: 'POST', body: JSON.stringify(form) })
      setForm({ name: '', region: '', notes: '' })
      await Promise.all([load(stageFilter), loadRegional()])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar lead')
    }
  }

  const setStage = (id: string, stage: string) => async () => {
    try {
      await api(`/api/v1/crm/leads/${id}/stage`, { method: 'POST', body: JSON.stringify({ stage }) })
      await Promise.all([load(stageFilter), loadRegional()])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao atualizar estágio')
    }
  }

  const stagesToShow = stageFilter ? [stageFilter] : allStages
  const grouped = stagesToShow.map((stage) => ({
    stage,
    items: leads.filter((l) => l.stage === stage),
  }))

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-red-400">{error}</p>}

      <section>
        <h2 className="text-lg font-medium">Novo lead</h2>
        {canWrite ? (
          <form onSubmit={createLead}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
            <Field label="Nome" value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })} required />
            <Field label="Região" value={form.region}
              onChange={(e) => setForm({ ...form, region: e.target.value })} />
            <Field label="Notas" value={form.notes}
              onChange={(e) => setForm({ ...form, notes: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar lead</button>
            </div>
          </form>
        ) : (
          <p className="mt-4 text-sm text-slate-500">Somente leitura.</p>
        )}
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Funil de leads</h2>
          <div className="w-48">
            <Select label="Estágio" value={stageFilter} onChange={(e) => changeFilter(e.target.value)}
              options={[
                { value: '', label: 'Todos' },
                ...allStages.map((s) => ({ value: s, label: stageLabels[s] })),
              ]} />
          </div>
        </div>
        <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {grouped.map(({ stage, items }) => (
            <div key={stage} className="rounded-xl border border-slate-800 bg-slate-900/40 p-4">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium text-slate-300">{stageLabels[stage] ?? stage}</h3>
                <span className="rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-400">{items.length}</span>
              </div>
              <div className="mt-3 space-y-2">
                {items.map((l) => {
                  const next = nextStage(l.stage)
                  return (
                    <div key={l.id} className="rounded-lg border border-slate-800 bg-slate-950/60 px-3 py-2 text-sm">
                      <div className="font-medium">{l.name}</div>
                      {l.region && <div className="text-xs text-slate-500">{l.region}</div>}
                      {l.notes && <div className="mt-1 text-xs text-slate-400">{l.notes}</div>}
                      {canWrite && l.stage !== 'won' && l.stage !== 'lost' && (
                        <div className="mt-2 flex gap-1">
                          {next && (
                            <button onClick={setStage(l.id, next)}
                              className="rounded bg-emerald-800 px-2 py-1 text-xs text-white hover:bg-emerald-700">
                              → {stageLabels[next]}
                            </button>
                          )}
                          {l.stage !== 'prospect' && (
                            <button onClick={setStage(l.id, 'won')}
                              className="rounded border border-emerald-800 px-2 py-1 text-xs text-emerald-300 hover:bg-emerald-900/40">
                              Ganho
                            </button>
                          )}
                          <button onClick={setStage(l.id, 'lost')}
                            className="rounded border border-red-900 px-2 py-1 text-xs text-red-300 hover:bg-red-950/40">
                            Perdido
                          </button>
                        </div>
                      )}
                    </div>
                  )
                })}
                {items.length === 0 && <p className="text-xs text-slate-600">Sem leads.</p>}
              </div>
            </div>
          ))}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Análise regional</h2>
        {regionalUnavailable ? (
          <p className="mt-4 text-sm text-slate-500">Relatório regional indisponível no momento.</p>
        ) : (
          <div className="mt-4">
            <DataTable headers={['Região', 'Leads', 'Ganhos', 'Perdidos', 'Win rate', 'Estágios']}
              rows={regional.map((r) => [
                r.region || '—',
                String(r.total),
                String(r.won),
                String(r.lost),
                fmtWinRate(r),
                Object.entries(r.stages).map(([s, n]) => `${stageLabels[s] ?? s}: ${n}`).join(' · '),
              ])}
              empty="Sem dados regionais." />
          </div>
        )}
      </section>
    </div>
  )
}
