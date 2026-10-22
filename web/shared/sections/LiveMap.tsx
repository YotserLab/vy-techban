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
  edge: '#38bdf8',
  domain: '#a78bfa',
  finance: '#34d399',
  infra: '#fbbf24',
  data: '#f472b6',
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
const NODE_R = 26

export function LiveMap() {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const particles = useRef<Particle[]>([])
  const status = useRef<Record<string, string>>({})
  const dead = useRef<Set<string>>(new Set())
  const [alive, setAlive] = useState(0)
  const [wsState, setWsState] = useState<'off' | 'on' | 'err'>('off')
  const [hover, setHover] = useState<string | null>(null)
  const [flow, setFlow] = useState<string | null>(null)
  const nodeAt = useCallback((id: string) => NODES.find((n) => n.id === id)!, [])

  const spawn = useCallback((from: string, to: string, color: string, label?: string) => {
    particles.current.push({ from: nodeAt(from), to: nodeAt(to), t: 0, speed: 0.008 + Math.random() * 0.006, color, label })
  }, [nodeAt])

  // Poll real status from the gateway.
  useEffect(() => {
    let stop = false
    const tick = () => api<{ services: Record<string, string> }>('/api/v1/platform/status')
      .then((s) => { if (!stop) status.current = s.services ?? {} })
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
          spawn(src, 'nats', '#fbbf24', msg.subject)
          for (const c of CONSUMERS) spawn('nats', c, '#f472b6')
          setAlive((n) => n + 1)
        }
      } catch { /* ignore malformed frames */ }
    }
    return () => ws.close()
  }, [spawn])

  const runFlow = useCallback((f: Flow) => {
    setFlow(f.name)
    for (let i = 0; i < f.path.length - 1; i++) {
      setTimeout(() => spawn(f.path[i], f.path[i + 1], '#38bdf8', f.name), i * 350)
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
      ctx.fillStyle = '#0f172a'
      ctx.fillRect(0, 0, W, H)

      // edges: gateway -> services, services -> nats, services -> postgres
      ctx.strokeStyle = '#1e293b'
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
          ctx.fillStyle = '#64748b'
          ctx.font = '9px ui-monospace, monospace'
          ctx.fillText(p.label.slice(0, 28), x + 6, y - 6)
        }
      }

      // nodes
      for (const n of NODES) {
        const real = status.current[n.id]
        const isDead = dead.current.has(n.id) || (real && real !== 'ready' && real !== 'up' && real !== 'ok')
        const unknown = !real && !dead.current.has(n.id) && !['nats', 'postgres'].includes(n.id)
        ctx.beginPath()
        ctx.arc(n.x, n.y, NODE_R, 0, Math.PI * 2)
        ctx.fillStyle = isDead ? '#7f1d1d' : '#1e293b'
        ctx.strokeStyle = isDead ? '#ef4444' : KIND_COLOR[n.kind]
        ctx.lineWidth = hover === n.id ? 3 : 1.5
        ctx.fill()
        ctx.stroke()
        ctx.fillStyle = isDead ? '#fca5a5' : unknown ? '#94a3b8' : '#e2e8f0'
        ctx.font = '10px ui-monospace, monospace'
        ctx.textAlign = 'center'
        ctx.fillText(n.label, n.x, n.y + 3)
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

  const onClick = useCallback((e: React.MouseEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const x = (e.clientX - rect.left) * (e.currentTarget.width / rect.width)
    const y = (e.clientY - rect.top) * (e.currentTarget.height / rect.height)
    const hit = NODES.find((n) => Math.hypot(n.x - x, n.y - y) < NODE_R)
    if (hit && !['gateway', 'nats', 'postgres'].includes(hit.id)) {
      if (dead.current.has(hit.id)) {
        dead.current.delete(hit.id)
      } else {
        dead.current.add(hit.id)
      }
      setHover((h) => (h === hit.id ? h : hit.id)) // force redraw frame info
    }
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
        <h2 className="text-lg font-semibold text-slate-100">Malha ao vivo</h2>
        <span className={`rounded px-2 py-0.5 text-xs ${wsState === 'on' ? 'bg-emerald-900 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
          realtime {wsState}
        </span>
        <span className="rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-400">{alive} eventos</span>
        {flow && <span className="rounded bg-sky-900 px-2 py-0.5 text-xs text-sky-300">▶ {flow}</span>}
      </div>
      <div className="flex flex-wrap gap-2">
        {FLOWS.map((f) => (
          <button key={f.name} onClick={() => runFlow(f)}
            className="rounded border border-slate-700 bg-slate-800 px-3 py-1 text-xs text-slate-200 hover:border-sky-500">
            {f.name}
          </button>
        ))}
        <span className="ml-auto self-center text-xs text-slate-500">clique num nó para simular falha</span>
      </div>
      <canvas ref={canvasRef} width={800} height={500}
        className="w-full rounded-lg border border-slate-800"
        onClick={onClick} onMouseMove={onMove} />
      <p className="text-xs text-slate-500">
        status real a cada 5s · eventos reais do JetStream via websocket · clique num nó para matar/reviver (simulado)
      </p>
    </section>
  )
}

function line(ctx: CanvasRenderingContext2D, a: Node, b: Node) {
  ctx.beginPath()
  ctx.moveTo(a.x, a.y)
  ctx.lineTo(b.x, b.y)
  ctx.stroke()
}
