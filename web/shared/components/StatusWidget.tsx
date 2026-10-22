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
  const style = db === 'up' ? 'text-ok-400' : db === 'down' ? 'text-bad-400' : 'text-fg-500'
  const label = db === 'up' ? 'online' : db === 'down' ? 'offline' : 'não configurado'
  return <span className={`font-mono text-xs ${style}`}>{label}</span>
}

function Item({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-2">
      <span className="text-[13px] text-fg-500">{label}</span>
      {children}
    </div>
  )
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
      <h2 className="text-base font-semibold tracking-tight">Status da plataforma</h2>
      <div className="mt-3 rounded-xl border border-ink-700 bg-ink-900 p-5">
        {failed ? (
          <p className="text-sm text-fg-500">
            Não foi possível consultar o status da plataforma agora. Tente novamente em instantes.
          </p>
        ) : !status ? (
          <p className="text-sm text-fg-600">Consultando status…</p>
        ) : (
          <div className="flex flex-wrap items-center gap-x-8 gap-y-3 text-sm">
            <Item label="Serviço">
              <StatusBadge status={status.status === 'ok' ? 'operational' : 'degraded'} />
            </Item>
            <Item label="Banco de dados">{dbChip(status.db)}</Item>
            <Item label="Uptime">
              <span className="font-mono text-[13px] text-fg-100">{formatUptime(status.uptime_seconds)}</span>
            </Item>
            <Item label="Módulos">
              <span className="font-mono text-[13px] text-fg-100">{status.modules ?? '—'}</span>
            </Item>
            <Item label="Versão">
              <span className="font-mono text-xs text-fg-300">{status.version ?? '—'}</span>
            </Item>
          </div>
        )}
        {status?.maintenance?.active && (
          <p className="mt-3 rounded-lg border border-warn-400/30 bg-warn-400/10 px-3 py-2 text-sm text-warn-400">
            Manutenção em andamento: {(status.maintenance.windows ?? []).map((w) => w.title).join(' · ') || 'janela ativa'}
          </p>
        )}
      </div>
    </section>
  )
}
