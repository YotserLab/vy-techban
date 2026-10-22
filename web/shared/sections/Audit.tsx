import { useCallback, useEffect, useState } from 'react'
import { api, getToken, type AuditEvent } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field } from '@shared/components/Field'

export function Audit() {
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [error, setError] = useState<string | null>(null)
  const [filters, setFilters] = useState({ entity: '', action: '' })

  const load = useCallback(async (entity = '', action = '') => {
    try {
      const params = new URLSearchParams()
      if (entity) params.set('entity', entity)
      if (action) params.set('action', action)
      const q = params.toString()
      const data = await api<{ events: AuditEvent[] }>(
        `/api/v1/audit/events/filtered${q ? `?${q}` : ''}`)
      setEvents(data.events ?? [])
    } catch {
      // O endpoint filtrado pode não estar disponível: busca a lista completa e filtra no cliente.
      try {
        const data = await api<{ events: AuditEvent[] }>('/api/v1/audit/events?limit=500')
        setEvents((data.events ?? []).filter((e) =>
          (!entity || e.entity === entity) && (!action || e.action === action)))
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Erro ao carregar')
      }
    }
  }, [])

  useEffect(() => { load() }, [load])

  const applyFilters = (e: React.FormEvent) => {
    e.preventDefault()
    void load(filters.entity, filters.action)
  }

  const exportCsv = async () => {
    try {
      const token = getToken()
      const res = await fetch('/api/v1/audit/export', {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const blob = await res.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'audit.csv'
      a.click()
      URL.revokeObjectURL(url)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao exportar')
    }
  }

  return (
    <div className="space-y-6">
      <form onSubmit={applyFilters}
        className="grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
        <Field label="Entidade" value={filters.entity}
          onChange={(e) => setFilters({ ...filters, entity: e.target.value })}
          placeholder="ex.: payment, partner" />
        <Field label="Ação" value={filters.action}
          onChange={(e) => setFilters({ ...filters, action: e.target.value })}
          placeholder="ex.: payment.create" />
        <div className="flex items-end gap-2">
          <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
            Filtrar
          </button>
          <button type="button" onClick={exportCsv}
            className="rounded-lg border border-slate-700 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">
            Exportar CSV
          </button>
        </div>
      </form>
      {error && <p className="text-sm text-red-400">{error}</p>}
      <DataTable
        headers={['Quando', 'Ação', 'Entidade', 'Ator']}
        rows={events.map((e) => [
          new Date(e.createdAt).toLocaleString('pt-BR'),
          e.action,
          `${e.entity} ${e.entityId?.slice(0, 8) ?? ''}`,
          e.actorId?.slice(0, 8) ?? '—',
        ])}
        empty="Nenhum evento registrado."
      />
    </div>
  )
}
