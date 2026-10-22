import { useCallback, useEffect, useState } from 'react'
import { api, type Asset, type Campaign, type PortfolioEntry } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { StatCard } from '@shared/components/StatCard'
import { StatusBadge } from '@shared/components/StatusBadge'
import { Field } from '@shared/components/Field'

const fmtBRL = (cents: number) =>
  (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

export function Portal({ canApprove }: { canApprove: boolean }) {
  const [portfolio, setPortfolio] = useState<PortfolioEntry[]>([])
  const [campaigns, setCampaigns] = useState<Campaign[]>([])
  const [assets, setAssets] = useState<Asset[]>([])
  const [assetsUnavailable, setAssetsUnavailable] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [campForm, setCampForm] = useState({ name: '', minBps: 0, maxBps: 300 })

  const load = useCallback(async () => {
    try {
      const [p, c] = await Promise.all([
        api<{ portfolio: PortfolioEntry[] }>('/api/v1/portal/portfolio'),
        api<{ campaigns: Campaign[] }>('/api/v1/campaigns'),
      ])
      setPortfolio(p.portfolio ?? [])
      setCampaigns(c.campaigns ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
    // Equipment list requires a different scope; fail softly when unavailable.
    try {
      const a = await api<{ assets: Asset[] }>('/api/v1/assets')
      setAssets(a.assets ?? [])
      setAssetsUnavailable(false)
    } catch {
      setAssets([])
      setAssetsUnavailable(true)
    }
  }, [])

  useEffect(() => { load() }, [load])

  const totalTpv = portfolio.reduce((acc, e) => acc + e.tpvCents, 0)

  const createCampaign = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/campaigns', {
        method: 'POST',
        body: JSON.stringify({ ...campForm, minBps: Number(campForm.minBps), maxBps: Number(campForm.maxBps), requiresApproval: true }),
      })
      setCampForm({ name: '', minBps: 0, maxBps: 300 })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar campanha')
    }
  }

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-red-400">{error}</p>}

      <section className="grid gap-4 sm:grid-cols-3">
        <StatCard label="Clientes na carteira" value={portfolio.length} />
        <StatCard label="TPV acumulado" value={fmtBRL(totalTpv)} />
        <StatCard label="Transações" value={portfolio.reduce((a, e) => a + e.payments, 0)} />
      </section>

      <section>
        <h2 className="text-lg font-medium">Carteira de clientes</h2>
        <div className="mt-4">
          <DataTable headers={['Cliente', 'Documento', 'Tipo', 'TPV', 'Transações']}
            rows={portfolio.map((e) => [e.person.name, e.person.document, e.person.kind, fmtBRL(e.tpvCents), String(e.payments)])}
            empty="Carteira vazia." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Campanhas de taxas</h2>
        <form onSubmit={createCampaign}
          className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
          <Field label="Nome" value={campForm.name} onChange={(e) => setCampForm({ ...campForm, name: e.target.value })} required />
          <Field label="Taxa mín. (bps)" type="number" value={campForm.minBps}
            onChange={(e) => setCampForm({ ...campForm, minBps: Number(e.target.value) })} />
          <Field label="Taxa máx. (bps)" type="number" value={campForm.maxBps}
            onChange={(e) => setCampForm({ ...campForm, maxBps: Number(e.target.value) })} />
          <div className="flex items-end">
            <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Criar</button>
          </div>
        </form>
        <div className="mt-4 space-y-2">
          {campaigns.map((c) => (
            <div key={c.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium">{c.name}</span>
                <span className="ml-3 text-slate-400">{(c.minBps / 100).toFixed(2)}% – {(c.maxBps / 100).toFixed(2)}%</span>
                <span className={`ml-3 rounded px-2 py-0.5 text-xs ${c.status === 'active' ? 'bg-emerald-900 text-emerald-300' : 'bg-amber-900 text-amber-300'}`}>
                  {c.status}
                </span>
              </div>
              {canApprove && c.status === 'pending_approval' && (
                <button onClick={async () => {
                  try {
                    await api(`/api/v1/campaigns/${c.id}/approve`, { method: 'POST' })
                    await load()
                  } catch (err) { setError(err instanceof Error ? err.message : 'Erro') }
                }} className="rounded bg-emerald-700 px-3 py-1 text-xs text-white">Aprovar</button>
              )}
            </div>
          ))}
          {campaigns.length === 0 && <p className="text-sm text-slate-500">Nenhuma campanha.</p>}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Equipamentos</h2>
        {assetsUnavailable ? (
          <p className="mt-4 text-sm text-slate-500">Lista de equipamentos indisponível para este perfil.</p>
        ) : (
          <div className="mt-4 space-y-2">
            {assets.map((a) => (
              <div key={a.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
                <div>
                  <span className="font-medium uppercase">{a.kind}</span>
                  <span className="ml-3 font-mono text-slate-400">{a.serial}</span>
                  {a.model && <span className="ml-3 text-slate-500">{a.model}</span>}
                  {a.assignedTo && <span className="ml-3 text-xs text-slate-500">resp. {a.assignedTo}</span>}
                </div>
                <div className="flex items-center gap-2">
                  {(a.status === 'returned' || a.status === 'retired') && (
                    <span className="rounded bg-amber-900/60 px-2 py-0.5 text-xs text-amber-300">atenção</span>
                  )}
                  <StatusBadge status={a.status} />
                </div>
              </div>
            ))}
            {assets.length === 0 && <p className="text-sm text-slate-500">Nenhum equipamento.</p>}
          </div>
        )}
      </section>
    </div>
  )
}
