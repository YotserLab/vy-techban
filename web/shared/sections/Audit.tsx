import { useCallback, useEffect, useState } from 'react'
import { api } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field } from '@shared/components/Field'

// Contrato real do audit-service: eventos JetStream consumidos e
// persistidos como trilha imutável (stream/seq/subject/payload).
export type AuditEvent = {
  id: string
  providerId?: string
  stream: string
  seq: number
  subject: string
  payload: string
  receivedAt: string
}

export function Audit() {
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [error, setError] = useState<string | null>(null)
  const [subject, setSubject] = useState('')

  const load = useCallback(async (sub = '') => {
    try {
      const q = sub ? `?subject=${encodeURIComponent(sub)}` : ''
      const data = await api<{ events: AuditEvent[] }>(`/api/v1/audit/events${q}`)
      setEvents(data.events ?? [])
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const applyFilters = (e: React.FormEvent) => {
    e.preventDefault()
    void load(subject)
  }

  // A API não tem endpoint de exportação — o CSV é gerado no cliente
  // a partir dos eventos já carregados.
  const exportCsv = () => {
    const esc = (v: string) => `"${v.replace(/"/g, '""')}"`
    const csv = [
      ['received_at', 'stream', 'seq', 'subject', 'payload'],
      ...events.map((e) => [e.receivedAt, e.stream, String(e.seq), e.subject, e.payload]),
    ].map((r) => r.map(esc).join(',')).join('\n')
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = 'audit.csv'
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="space-y-6">
      <form onSubmit={applyFilters}
        className="grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-4">
        <Field label="Assunto" value={subject}
          onChange={(e) => setSubject(e.target.value)}
          placeholder="ex.: payment.created" />
        <div className="flex items-end gap-2">
          <button className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300">
            Filtrar
          </button>
          <button type="button" onClick={exportCsv}
            className="rounded-lg border border-ink-600 px-4 py-2 text-sm text-fg-300 hover:bg-ink-800">
            Exportar CSV
          </button>
        </div>
      </form>
      {error && <p className="text-sm text-bad-400">{error}</p>}
      <DataTable
        headers={['Quando', 'Assunto', 'Stream', 'Seq', 'Payload']}
        rows={events.map((e) => [
          new Date(e.receivedAt).toLocaleString('pt-BR'),
          <span className="font-mono text-xs">{e.subject}</span>,
          e.stream,
          String(e.seq),
          <span className="font-mono text-xs text-fg-500">
            {e.payload.length > 80 ? e.payload.slice(0, 80) + '…' : e.payload}
          </span>,
        ])}
        empty="Nenhum evento registrado."
      />
    </div>
  )
}
