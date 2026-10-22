import { useEffect, useState } from 'react'
import { api, type PlatformStatus } from '@shared/lib/api'
import { StatusBadge } from './StatusBadge'

function formatUptime(seconds?: number): string {
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) return '—'
  const total = Math.floor(seconds)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  if (h > 0) return `${h}h ${m}m`
  if (m > 0) return `${m}m ${s}s`
  return `${s}s`
}

const dbChip = (db?: string) => {
  const style = db === 'up'
    ? 'bg-emerald-900/60 text-emerald-300'
    : db === 'down'
      ? 'bg-red-900/60 text-red-300'
      : 'bg-slate-800 text-slate-400'
  const label = db === 'up' ? 'online' : db === 'down' ? 'offline' : 'não configurado'
  return <span className={`rounded px-2 py-0.5 text-xs ${style}`}>{label}</span>
}

export function StatusWidget() {
  const [status, setStatus] = useState<PlatformStatus | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let cancelled = false
    api<PlatformStatus>('/api/v1/platform/status')
      .then((data) => { if (!cancelled) setStatus(data) })
      .catch(() => { if (!cancelled) setFailed(true) })
    return () => { cancelled = true }
  }, [])

  return (
    <section>
      <h2 className="text-lg font-medium">Status da plataforma</h2>
      <div className="mt-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5">
        {failed ? (
          <p className="text-sm text-slate-400">
            Não foi possível consultar o status da plataforma agora. Tente novamente em instantes.
          </p>
        ) : !status ? (
          <p className="text-sm text-slate-500">Consultando status…</p>
        ) : (
          <div className="flex flex-wrap items-center gap-x-8 gap-y-3 text-sm">
            <div className="flex items-center gap-2">
              <span className="text-slate-400">Serviço</span>
              <StatusBadge status={status.status === 'ok' ? 'operational' : 'degraded'} />
            </div>
            <div className="flex items-center gap-2">
              <span className="text-slate-400">Banco de dados</span>
              {dbChip(status.db)}
            </div>
            <div className="flex items-center gap-2">
              <span className="text-slate-400">Uptime</span>
              <span className="font-medium">{formatUptime(status.uptime_seconds)}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-slate-400">Módulos</span>
              <span className="font-medium">{status.modules ?? '—'}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-slate-400">Versão</span>
              <span className="font-mono text-xs">{status.version ?? '—'}</span>
            </div>
          </div>
        )}
        {status?.maintenance?.active && (
          <p className="mt-3 rounded-lg border border-amber-800 bg-amber-950/40 px-3 py-2 text-sm text-amber-300">
            Manutenção em andamento: {(status.maintenance.windows ?? []).map((w) => w.title).join(' · ') || 'janela ativa'}
          </p>
        )}
      </div>
    </section>
  )
}
