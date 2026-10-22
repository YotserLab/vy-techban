import { useCallback, useEffect, useRef, useState } from 'react'
import { api, getToken } from '@shared/lib/api'

// Live topology map: real node status from /platform/status, real domain
// events animated over the bus via /realtime, plus a flow emulator to
// rehearse request paths and node failures.

type NodeKind = 'edge' | 'domain' | 'finance' | 'infra' | 'data'

type Node = {
  id: string
  label: string
  x: number
  y: number
  kind: NodeKind
}

const NODES: Node[] = [
  { id: 'gateway', label: 'gateway', x: 90, y: 190, kind: 'edge' },
  { id: 'authn', label: 'authn', x: 240, y: 60, kind: 'edge' },
  { id: 'authz', label: 'authz', x: 240, y: 140, kind: 'edge' },
  { id: 'provider', label: 'provider', x: 240, y: 220, kind: 'domain' },
  { id: 'person', label: 'person', x: 240, y: 300, kind: 'domain' },
  { id: 'commercial', label: 'commercial', x: 380, y: 60, kind: 'domain' },
  { id: 'equipment', label: 'equipment', x: 380, y: 140, kind: 'domain' },
  { id: 'whitelabel', label: 'whitelabel', x: 380, y: 220, kind: 'domain' },
  { id: 'notification', label: 'notification', x: 380, y: 300, kind: 'data' },
  { id: 'wallet', label: 'wallet', x: 540, y: 60, kind: 'finance' },
  { id: 'charge', label: 'charge', x: 540, y: 140, kind: 'finance' },
  { id: 'debit', label: 'debit', x: 540, y: 220, kind: 'finance' },
  { id: 'link', label: 'link', x: 540, y: 300, kind: 'finance' },
  { id: 'vault', label: 'vault', x: 540, y: 370, kind: 'finance' },
  { id: 'settlement', label: 'settlement', x: 680, y: 100, kind: 'finance' },
  { id: 'benefits', label: 'benefits', x: 680, y: 180, kind: 'domain' },
  { id: 'products', label: 'products', x: 680, y: 260, kind: 'domain' },
  { id: 'audit', label: 'audit', x: 680, y: 370, kind: 'data' },
  { id: 'nats', label: 'NATS JetStream', x: 420, y: 450, kind: 'infra' },
  { id: 'postgres', label: 'PostgreSQL ×18', x: 200, y: 450, kind: 'infra' },
]

const KIND_COLOR: Record<NodeKind, string> = {
  edge: '#5b9df5',
  domain: '#8b7ce8',
  finance: '#3dd68c',
  infra: '#f0a840',
  data: '#e07ba8',
}

type Particle = {
  from: Node
  to: Node
  t: number
  speed: number
  color: string
  label?: string
}

type Flow = { name: string; path: string[] }

const FLOWS: Flow[] = [
  { name: 'Login', path: ['gateway', 'authn', 'provider', 'authn', 'authz', 'gateway'] },
  { name: 'Pagamento PIX', path: ['gateway', 'charge', 'nats', 'audit'] },
  { name: 'Checkout público', path: ['gateway', 'link', 'charge', 'nats', 'audit'] },
  { name: 'Settlement', path: ['gateway', 'settlement', 'charge', 'settlement', 'wallet', 'nats', 'audit'] },
  { name: 'Evento de domínio', path: ['person', 'nats', 'notification', 'nats', 'audit'] },
]

const CONSUMERS = new Set(['notification', 'audit'])
const NO_PROBE = new Set(['gateway', 'nats', 'postgres'])
const SLOW_MS = 300
const NODE_R = 26

type NodeHealth = { status: string; latencyMs: number }
type ServiceDetail = {
  service: string
  upstream: string
  liveness: { http: number; latencyMs: number; body: Record<string, unknown> | null }
  readiness: { http: number; latencyMs: number; body: Record<string, unknown> | null }
  time: string
}

// Ring: green = ready and fast, amber = degraded or slow (overloaded /
// failing dependency), red = down/sim-dead, gray = unprobed.
function ringColor(id: string, health: Record<string, NodeHealth>, deadSet: Set<string>): string {
  if (deadSet.has(id)) return '#ef4444'
  if (NO_PROBE.has(id)) return '#4b5563'
  const h = health[id]
  if (!h) return '#4b5563'
  if (h.status === 'down' || h.status === 'error' || h.status === 'unknown') return '#ef4444'
  if (h.status === 'degraded' || h.latencyMs > SLOW_MS) return '#f0a840'
  return '#3dd68c'
}

export function LiveMap() {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const particles = useRef<Particle[]>([])
  const status = useRef<Record<string, string>>({})
  const health = useRef<Record<string, NodeHealth>>({})
  const dead = useRef<Set<string>>(new Set())
  const clickTimer = useRef<number>(0)
  const [alive, setAlive] = useState(0)
  const [wsState, setWsState] = useState<'off' | 'on' | 'err'>('off')
  const [hover, setHover] = useState<string | null>(null)
  const [flow, setFlow] = useState<string | null>(null)
  const [detail, setDetail] = useState<{ id: string; simDead: boolean } | null>(null)
  const nodeAt = useCallback((id: string) => NODES.find((n) => n.id === id)!, [])

  const spawn = useCallback((from: string, to: string, color: string, label?: string) => {
    particles.current.push({ from: nodeAt(from), to: nodeAt(to), t: 0, speed: 0.008 + Math.random() * 0.006, color, label })
  }, [nodeAt])

  // Poll real status from the gateway.
  useEffect(() => {
    let stop = false
    const tick = () => api<{ services: Record<string, string>; health?: Record<string, NodeHealth> }>('/api/v1/platform/status')
      .then((s) => {
        if (stop) return
        status.current = s.services ?? {}
        health.current = s.health ?? {}
      })
      .catch(() => {})
    tick()
    const id = setInterval(tick, 5000)
    return () => { stop = true; clearInterval(id) }
  }, [])

  // Real events: every domain event becomes a particle on the bus.
  useEffect(() => {
    const token = getToken()
    if (!token) return
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const ws = new WebSocket(`${proto}://${location.host}/api/v1/realtime?token=${token}`)
    ws.onopen = () => setWsState('on')
    ws.onerror = () => setWsState('err')
    ws.onmessage = (e) => {
      try {
        const msg = JSON.parse(e.data)
        const src = String(msg.subject ?? '').split('.')[0]
        if (src && NODES.some((n) => n.id === src)) {
          spawn(src, 'nats', '#f0a840', msg.subject)
          for (const c of CONSUMERS) spawn('nats', c, '#e07ba8')
          setAlive((n) => n + 1)
        }
      } catch { /* ignore malformed frames */ }
    }
    return () => ws.close()
  }, [spawn])

  const runFlow = useCallback((f: Flow) => {
    setFlow(f.name)
    for (let i = 0; i < f.path.length - 1; i++) {
      setTimeout(() => spawn(f.path[i], f.path[i + 1], '#5b9df5', f.name), i * 350)
    }
    setTimeout(() => setFlow(null), f.path.length * 350 + 400)
  }, [spawn])

  // Render loop.
  useEffect(() => {
    const cv = canvasRef.current!
    const ctx = cv.getContext('2d')!
    let raf = 0
    const draw = () => {
      const { width: W, height: H } = cv
      ctx.clearRect(0, 0, W, H)
      ctx.fillStyle = '#0b0e14'
      ctx.fillRect(0, 0, W, H)

      // edges: gateway -> services, services -> nats, services -> postgres
      ctx.strokeStyle = '#1b2030'
      ctx.lineWidth = 1
      for (const n of NODES) {
        if (['gateway', 'nats', 'postgres'].includes(n.id)) continue
        line(ctx, nodeAt('gateway'), n)
        line(ctx, n, nodeAt('nats'))
      }
      for (const n of NODES.filter((n) => !['nats', 'postgres'].includes(n.id))) {
        ctx.setLineDash([2, 4])
        line(ctx, n, nodeAt('postgres'))
        ctx.setLineDash([])
      }

      // particles
      particles.current = particles.current.filter((p) => p.t < 1)
      for (const p of particles.current) {
        p.t += p.speed
        const x = p.from.x + (p.to.x - p.from.x) * p.t
        const y = p.from.y + (p.to.y - p.from.y) * p.t
        ctx.beginPath()
        ctx.arc(x, y, 4, 0, Math.PI * 2)
        ctx.fillStyle = p.color
        ctx.shadowBlur = 10
        ctx.shadowColor = p.color
        ctx.fill()
        ctx.shadowBlur = 0
        if (p.label && p.t < 0.55) {
          ctx.fillStyle = '#6b7488'
          ctx.font = '9px ui-monospace, monospace'
          ctx.fillText(p.label.slice(0, 28), x + 6, y - 6)
        }
      }

      // nodes
      for (const n of NODES) {
        const real = status.current[n.id]
        const isDead = dead.current.has(n.id) || (real && real !== 'ready' && real !== 'up' && real !== 'ok')
        const unknown = !real && !dead.current.has(n.id) && !NO_PROBE.has(n.id)
        ctx.beginPath()
        ctx.arc(n.x, n.y, NODE_R, 0, Math.PI * 2)
        ctx.fillStyle = isDead ? '#7f1d1d' : '#1b2030'
        ctx.strokeStyle = isDead ? '#ef4444' : KIND_COLOR[n.kind]
        ctx.lineWidth = hover === n.id ? 3 : 1.5
        ctx.fill()
        ctx.stroke()
        // inner ring: live probe status (green ok / amber slow-degraded /
        // red down / gray unprobed)
        ctx.beginPath()
        ctx.arc(n.x, n.y, NODE_R - 8, 0, Math.PI * 2)
        ctx.strokeStyle = ringColor(n.id, health.current, dead.current)
        ctx.lineWidth = 3
        ctx.stroke()
        ctx.fillStyle = isDead ? '#fca5a5' : unknown ? '#97a0b4' : '#e8ecf4'
        ctx.font = '10px ui-monospace, monospace'
        ctx.textAlign = 'center'
        ctx.fillText(n.label, n.x, n.y + 3)
        const lat = health.current[n.id]?.latencyMs
        if (!isDead && lat != null && lat >= 0) {
          ctx.fillStyle = '#6b7488'
          ctx.font = '8px ui-monospace, monospace'
          ctx.fillText(`${lat}ms`, n.x, n.y + NODE_R + 11)
        }
        if (isDead) {
          ctx.fillStyle = '#ef4444'
          ctx.font = '9px ui-monospace, monospace'
          ctx.fillText(real ? real : 'dead (sim)', n.x, n.y + NODE_R + 12)
        }
      }
      raf = requestAnimationFrame(draw)
    }
    raf = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(raf)
  }, [hover, nodeAt])

  const hitNode = (e: React.MouseEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - rect.left) * (e.currentTarget.width / rect.width)
    const y = (e.clientY - rect.top) * (e.currentTarget.height / rect.height)
    return NODES.find((n) => Math.hypot(n.x - x, n.y - y) < NODE_R)
  }

  // Single click toggles the simulated kill; the 220ms delay lets a
  // double click cancel it and open the detail modal instead.
  const onClick = useCallback((e: React.MouseEvent<HTMLCanvasElement>) => {
    const hit = hitNode(e)
    if (!hit || NO_PROBE.has(hit.id)) return
    window.clearTimeout(clickTimer.current)
    clickTimer.current = window.setTimeout(() => {
      if (dead.current.has(hit.id)) {
        dead.current.delete(hit.id)
      } else {
        dead.current.add(hit.id)
      }
      setHover((h) => (h === hit.id ? h : hit.id)) // force redraw frame info
    }, 220)
  }, [])

  const onDoubleClick = useCallback((e: React.MouseEvent<HTMLCanvasElement>) => {
    window.clearTimeout(clickTimer.current)
    const hit = hitNode(e)
    if (hit) setDetail({ id: hit.id, simDead: dead.current.has(hit.id) })
  }, [])

  const onMove = useCallback((e: React.MouseEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - rect.left) * (e.currentTarget.width / rect.width)
    const y = (e.clientY - rect.top) * (e.currentTarget.height / rect.height)
    const hit = NODES.find((n) => Math.hypot(n.x - x, n.y - y) < NODE_R)
    setHover(hit?.id ?? null)
    e.currentTarget.style.cursor = hit && !['nats', 'postgres'].includes(hit.id) ? 'pointer' : 'default'
  }, [])

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-lg font-semibold text-fg-100">Malha ao vivo</h2>
        <span className={`rounded px-2 py-0.5 text-xs ${wsState === 'on' ? 'bg-ok-400/10 text-ok-400' : 'bg-ink-800 text-fg-500'}`}>
          realtime {wsState}
        </span>
        <span className="rounded bg-ink-800 px-2 py-0.5 text-xs text-fg-500">{alive} eventos</span>
        {flow && <span className="rounded bg-info-400/10 px-2 py-0.5 text-xs text-info-400">▶ {flow}</span>}
      </div>
      <div className="flex flex-wrap gap-2">
        {FLOWS.map((f) => (
          <button key={f.name} onClick={() => runFlow(f)}
            className="rounded border border-ink-600 bg-ink-800 px-3 py-1 text-xs text-fg-100 hover:border-info-400">
            {f.name}
          </button>
        ))}
        <span className="ml-auto self-center text-xs text-fg-600">
          clique: simular falha · duplo clique: detalhes
        </span>
      </div>
      <canvas ref={canvasRef} width={800} height={500}
        className="w-full rounded-lg border border-ink-700"
        onClick={onClick} onDoubleClick={onDoubleClick} onMouseMove={onMove} />
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-fg-600">
        <span className="flex items-center gap-1"><i className="inline-block h-2 w-2 rounded-full" style={{ background: '#3dd68c' }} /> saudável</span>
        <span className="flex items-center gap-1"><i className="inline-block h-2 w-2 rounded-full" style={{ background: '#f0a840' }} /> degradado/lento (&gt;{SLOW_MS}ms)</span>
        <span className="flex items-center gap-1"><i className="inline-block h-2 w-2 rounded-full" style={{ background: '#ef4444' }} /> parado</span>
        <span className="flex items-center gap-1"><i className="inline-block h-2 w-2 rounded-full" style={{ background: '#4b5563' }} /> sem probe</span>
        <span className="ml-auto">status real a cada 5s · eventos reais do JetStream via websocket</span>
      </div>
      {detail && <NodeDetail id={detail.id} simDead={detail.simDead} onClose={() => setDetail(null)} />}
    </section>
  )
}

// NodeDetail is the double-click modal: full liveness + readiness of the
// service, refreshed every 5s while open.
function NodeDetail({ id, simDead, onClose }: {
  id: string
  simDead: boolean
  onClose: () => void
}) {
  const [data, setData] = useState<ServiceDetail | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const node = NODES.find((n) => n.id === id)!
  const infra = NO_PROBE.has(id)

  useEffect(() => {
    if (infra) return
    let stop = false
    const load = () => api<ServiceDetail>(`/api/v1/platform/status/${id}`)
      .then((d) => { if (!stop) { setData(d); setErr(null) } })
      .catch((e) => { if (!stop) setErr(e instanceof Error ? e.message : 'falha na consulta') })
    load()
    const t = setInterval(load, 5000)
    return () => { stop = true; clearInterval(t) }
  }, [id, infra])

  const live = data?.liveness.body
  const ready = data?.readiness.body
  const failed = (ready?.failed ?? {}) as Record<string, string>

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink-950/80 p-4" onClick={onClose}>
      <div className="w-full max-w-md rounded-xl border border-ink-700 bg-ink-900 p-5 shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start justify-between">
          <div>
            <h3 className="font-mono text-lg font-semibold text-fg-100">{node.label}</h3>
            <p className="text-xs text-fg-500">{node.kind} · {data?.upstream ?? '—'}</p>
          </div>
          <button onClick={onClose} className="rounded border border-ink-600 px-2 py-0.5 text-xs text-fg-500 hover:border-fg-500">✕</button>
        </div>

        {simDead && <p className="mt-3 rounded border border-bad-400/40 bg-bad-400/10 px-3 py-2 text-xs text-bad-400">falha simulada ativa — o nó aparece parado na malha, mas o serviço real não foi afetado</p>}
        {infra && <p className="mt-3 text-sm text-fg-500">Nó de infraestrutura — sem probe via gateway. Status inferido pelos checks de readiness dos serviços.</p>}
        {!infra && err && <p className="mt-3 rounded border border-bad-400/40 bg-bad-400/10 px-3 py-2 text-xs text-bad-400">{err}</p>}
        {!infra && !err && !data && <p className="mt-3 text-sm text-fg-500">consultando…</p>}

        {data && (
          <div className="mt-4 space-y-3 text-sm">
            <Row label="Status">
              <span className="font-mono" style={{ color: detailColor(data) }}>
                {detailLabel(data)}
              </span>
            </Row>
            <Row label="Liveness">
              <span className="font-mono text-fg-100">
                HTTP {data.liveness.http || '—'} · {data.liveness.latencyMs}ms · {String(live?.status ?? '—')} · v{String(live?.version ?? '?')}
              </span>
            </Row>
            <Row label="Readiness">
              <span className="font-mono text-fg-100">
                HTTP {data.readiness.http || '—'} · {data.readiness.latencyMs}ms · {String(ready?.status ?? '—')}
              </span>
            </Row>
            {Object.keys(failed).length > 0 && (
              <div>
                <p className="text-xs text-fg-500">dependências falhando</p>
                <ul className="mt-1 space-y-1">
                  {Object.entries(failed).map(([dep, why]) => (
                    <li key={dep} className="rounded bg-bad-400/10 px-2 py-1 font-mono text-xs text-bad-400">
                      {dep}: {why}
                    </li>
                  ))}
                </ul>
              </div>
            )}
            <p className="text-right text-[10px] text-fg-600">atualizado {new Date(data.time).toLocaleTimeString('pt-BR')} · refresh 5s</p>
          </div>
        )}
      </div>
    </div>
  )
}

// Modal aggregate: readiness wins (it reflects dependency checks).
function detailLabel(d: ServiceDetail): string {
  const st = d.readiness.body?.status ?? d.liveness.body?.status
  return `${String(st ?? (d.liveness.http ? 'sem resposta' : 'down'))} · ${d.readiness.latencyMs}ms`
}

function detailColor(d: ServiceDetail): string {
  const st = String(d.readiness.body?.status ?? d.liveness.body?.status ?? '')
  if (st === 'ready' || st === 'ok' || st === 'up') return d.readiness.latencyMs > SLOW_MS ? '#f0a840' : '#3dd68c'
  if (st === 'degraded') return '#f0a840'
  return '#ef4444'
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <span className="text-xs text-fg-500">{label}</span>
      {children}
    </div>
  )
}

function line(ctx: CanvasRenderingContext2D, a: Node, b: Node) {
  ctx.beginPath()
  ctx.moveTo(a.x, a.y)
  ctx.lineTo(b.x, b.y)
  ctx.stroke()
}
