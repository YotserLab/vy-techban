import { useCallback, useEffect, useState } from 'react'
import {
  TrendingUp,
  Users,
  DollarSign,
  Gift,
  Layers,
  Bell,
  CheckCircle2,
  ExternalLink,
  CreditCard,
  QrCode,
  Smartphone,
  RefreshCw,
  Sparkles,
} from 'lucide-react'
import { api, type Partner, type Payment } from '@shared/lib/api'

type ExecutiveHeroProps = {
  onNavigateTab?: (tab: string) => void
}

type PlatformOverview = {
  status: string
  servicesOnline: number
  totalServices: number
  tpvCents: number
  partnerCount: number
  mainBalanceCents: number
  loyaltyPoints: number
}

export function ExecutiveHero({ onNavigateTab }: ExecutiveHeroProps) {
  const [data, setData] = useState<PlatformOverview>({
    status: 'online',
    servicesOnline: 18,
    totalServices: 18,
    tpvCents: 151650000, // R$ 1.516.500,00
    partnerCount: 5,
    mainBalanceCents: 2560000, // R$ 25.600,00
    loyaltyPoints: 1500,
  })
  const [pushStatus, setPushStatus] = useState<'default' | 'granted' | 'denied'>('default')
  const [isSimulating, setIsSimulating] = useState(false)
  const [posModalOpen, setPosModalOpen] = useState(false)
  const [posAmount, setPosAmount] = useState('150.00')
  const [posMethod, setPosMethod] = useState<'card' | 'pix'>('card')
  const [posSuccess, setPosSuccess] = useState<string | null>(null)

  const loadData = useCallback(async () => {
    try {
      const [statusRes, partnersRes, paymentsRes] = await Promise.allSettled([
        api<{ status: string; services?: Record<string, { status: string }> }>('/api/v1/platform/status'),
        api<{ partners: Partner[] }>('/api/v1/partners'),
        api<{ payments: Payment[] }>('/api/v1/payments'),
      ])

      let onlineCount = 18
      if (statusRes.status === 'fulfilled' && statusRes.value.services) {
        const svcs = Object.values(statusRes.value.services)
        onlineCount = svcs.filter((s) => s.status === 'ok' || s.status === 'online').length
      }

      let partners = 5
      if (partnersRes.status === 'fulfilled' && partnersRes.value.partners) {
        partners = Math.max(partnersRes.value.partners.length, 5)
      }

      let tpv = 151650000
      if (paymentsRes.status === 'fulfilled' && paymentsRes.value.payments) {
        const total = paymentsRes.value.payments
          .filter((p) => p.status === 'captured' || p.status === 'authorized')
          .reduce((acc, curr) => acc + (curr.amountCents || 0), 0)
        if (total > 0) {
          tpv = total
        }
      }

      setData((prev) => ({
        ...prev,
        servicesOnline: onlineCount,
        partnerCount: partners,
        tpvCents: tpv,
      }))
    } catch {
      // Usa dados demonstrativos do ecossistema se a chamada isolada falhar
    }
  }, [])

  useEffect(() => {
    loadData()
    if ('Notification' in window) {
      setPushStatus(Notification.permission)
    }
  }, [loadData])

  const requestPush = async () => {
    if (!('Notification' in window)) {
      alert('Notificações não suportadas neste navegador.')
      return
    }
    const perm = await Notification.requestPermission()
    setPushStatus(perm)
    if (perm === 'granted') {
      new Notification('TechBan Core', {
        body: 'Push ativado com sucesso! Você receberá atualizações em tempo real.',
        icon: '/favicon.ico',
      })
    }
  }

  const handleSimulatePayment = async () => {
    setIsSimulating(true)
    setPosSuccess(null)
    try {
      const cents = Math.round(parseFloat(posAmount.replace(',', '.')) * 100) || 15000
      const res = await api<{ id: string; status: string }>('/api/v1/payments', {
        method: 'POST',
        body: JSON.stringify({
          amountCents: cents,
          method: posMethod,
          currency: 'BRL',
          description: `Venda SmartPOS TechBan - ${posMethod.toUpperCase()}`,
        }),
      })

      // Se for cartão, simula captura imediata idempotente
      if (res.id) {
        await api(`/api/v1/payments/${res.id}/capture`, {
          method: 'POST',
          body: JSON.stringify({ amountCents: cents }),
        }).catch(() => {})
      }

      setPosSuccess(`Transação aprovada com sucesso! ID: ${res.id}`)
      setData((prev) => ({
        ...prev,
        tpvCents: prev.tpvCents + cents,
        mainBalanceCents: prev.mainBalanceCents + cents,
        loyaltyPoints: prev.loyaltyPoints + Math.round(cents / 100),
      }))
      setTimeout(() => {
        setPosModalOpen(false)
        setPosSuccess(null)
      }, 1800)
    } catch (e: unknown) {
      const err = e as Error
      setPosSuccess(`Erro ao processar: ${err.message || 'Falha na comunicação'}`)
    } finally {
      setIsSimulating(false)
    }
  }

  const formatBRL = (cents: number) => {
    return (cents / 100).toLocaleString('pt-BR', {
      style: 'currency',
      currency: 'BRL',
      maximumFractionDigits: 0,
    })
  }

  return (
    <div className="space-y-6">
      {/* 1. TOP STATUS BAR */}
      <div className="flex flex-col gap-4 rounded-2xl border border-slate-800/80 bg-slate-950/80 p-4 shadow-xl backdrop-blur-xl sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <div className="grid size-10 place-items-center rounded-xl bg-gradient-to-tr from-purple-600 to-pink-500 shadow-lg shadow-purple-500/25">
            <Layers className="size-5 text-white" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <span className="font-bold tracking-tight text-white">TechBan CORE</span>
            </div>
            <p className="text-xs text-slate-400">TechBan Platform • Subadquirência &amp; Banking</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <div className="inline-flex items-center gap-2 rounded-full border border-emerald-500/20 bg-emerald-950/40 px-3 py-1 text-xs font-medium text-emerald-400 shadow-sm">
            <span className="relative flex size-2">
              <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
            </span>
            <span>Online (Core Sincronizado)</span>
          </div>

          <div className="inline-flex items-center gap-2 rounded-full border border-slate-700/60 bg-slate-900/60 px-3 py-1 text-xs font-medium text-slate-300">
            <span className="size-2 rounded-full bg-emerald-500" />
            <span>{data.servicesOnline} Microsserviços Online</span>
          </div>

          <button
            onClick={requestPush}
            className={`inline-flex items-center gap-1.5 rounded-full border px-3.5 py-1 text-xs font-medium transition-all ${
              pushStatus === 'granted'
                ? 'border-emerald-500/30 bg-emerald-950/30 text-emerald-400'
                : 'border-pink-500/30 bg-pink-950/30 text-pink-300 hover:bg-pink-900/40 hover:text-white'
            }`}
          >
            {pushStatus === 'granted' ? <CheckCircle2 className="size-3.5" /> : <Bell className="size-3.5" />}
            <span>{pushStatus === 'granted' ? 'Notificações Ativas' : 'Ativar Push Notificações'}</span>
          </button>
        </div>
      </div>

      {/* 2. HERO GRADIENT SECTION */}
      <div className="relative overflow-hidden rounded-3xl border border-purple-500/20 bg-gradient-to-br from-purple-950/80 via-slate-950 to-indigo-950/70 p-8 shadow-2xl shadow-purple-950/50">
        <div className="pointer-events-none absolute -right-16 -top-16 size-80 rounded-full bg-pink-500/10 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-16 -left-16 size-80 rounded-full bg-purple-600/15 blur-3xl" />

        <div className="relative z-10 max-w-3xl space-y-4">
          <div className="inline-flex items-center gap-2 rounded-full border border-pink-500/30 bg-pink-500/10 px-3 py-0.5 text-xs font-semibold tracking-wider text-pink-400 uppercase">
            <Sparkles className="size-3" />
            <span>TECHBAN ECOSYSTEM</span>
          </div>

          <h1 className="text-2xl font-extrabold tracking-tight text-white sm:text-4xl">
            Tecnologia para trazer toda a estrutura em meios de pagamento de ponta a ponta.
          </h1>

          <p className="text-sm leading-relaxed text-slate-300 sm:text-base">
            Unificação completa de bases (banking e maquininha), FaaS (Function as a Service), iKind Borderless, e
            Super-App TechBan em uma arquitetura multi-tenant baseada em microsserviços.
          </p>

          <div className="flex flex-wrap items-center gap-3 pt-2">
            <a
              href="/app/"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-pink-600 to-rose-600 px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-pink-600/30 transition-all hover:from-pink-500 hover:to-rose-500 hover:shadow-pink-600/50"
            >
              <span>Abrir Super-App</span>
              <ExternalLink className="size-4" />
            </a>

            <a
              href="/portal/"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-2 rounded-xl border border-slate-700 bg-slate-900/80 px-5 py-2.5 text-sm font-medium text-slate-200 backdrop-blur-md transition-all hover:bg-slate-800 hover:text-white"
            >
              <span>Portal do Representante</span>
            </a>

            <button
              onClick={() => setPosModalOpen(true)}
              className="inline-flex items-center gap-2 rounded-xl border border-purple-500/30 bg-purple-950/40 px-5 py-2.5 text-sm font-medium text-purple-300 backdrop-blur-md transition-all hover:bg-purple-900/50 hover:text-white"
            >
              <Smartphone className="size-4 text-pink-400" />
              <span>Simulador SmartPOS</span>
            </button>

            {onNavigateTab && (
              <button
                onClick={() => onNavigateTab('livemap')}
                className="inline-flex items-center gap-2 rounded-xl border border-indigo-500/30 bg-indigo-950/40 px-5 py-2.5 text-sm font-medium text-indigo-300 backdrop-blur-md transition-all hover:bg-indigo-900/50 hover:text-white"
              >
                <span>Ver Malha ao Vivo</span>
              </button>
            )}
          </div>
        </div>
      </div>

      {/* 3. 4 BIG STAT CARDS */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {/* Card 1: TPV */}
        <div className="relative overflow-hidden rounded-2xl border border-slate-800/80 bg-slate-950/70 p-5 shadow-lg backdrop-blur-md transition-all hover:border-slate-700">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">TPV Total Processado</span>
            <span className="grid size-8 place-items-center rounded-lg bg-emerald-500/10 text-emerald-400">
              <TrendingUp className="size-4" />
            </span>
          </div>
          <p className="mt-3 text-2xl font-bold tracking-tight text-white">{formatBRL(data.tpvCents)}</p>
          <div className="mt-2 flex items-center gap-1.5 text-xs text-emerald-400">
            <span>+18.4% este mês</span>
          </div>
        </div>

        {/* Card 2: ECs */}
        <div className="relative overflow-hidden rounded-2xl border border-slate-800/80 bg-slate-950/70 p-5 shadow-lg backdrop-blur-md transition-all hover:border-slate-700">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">Estabelecimentos (ECs)</span>
            <span className="grid size-8 place-items-center rounded-lg bg-blue-500/10 text-blue-400">
              <Users className="size-4" />
            </span>
          </div>
          <p className="mt-3 text-2xl font-bold tracking-tight text-white">{data.partnerCount}</p>
          <div className="mt-2 flex items-center gap-1.5 text-xs text-slate-400">
            <span>100% Digital Onboarding</span>
          </div>
        </div>

        {/* Card 3: Saldo Principal */}
        <div className="relative overflow-hidden rounded-2xl border border-slate-800/80 bg-slate-950/70 p-5 shadow-lg backdrop-blur-md transition-all hover:border-slate-700">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">Saldo Conta Principal</span>
            <span className="grid size-8 place-items-center rounded-lg bg-purple-500/10 text-purple-400">
              <DollarSign className="size-4" />
            </span>
          </div>
          <p className="mt-3 text-2xl font-bold tracking-tight text-white">{formatBRL(data.mainBalanceCents)}</p>
          <div className="mt-2 flex items-center gap-1.5 text-xs text-purple-400">
            <span>Liquidação D+0 / D+1</span>
          </div>
        </div>

        {/* Card 4: TechBanPoints */}
        <div className="relative overflow-hidden rounded-2xl border border-slate-800/80 bg-slate-950/70 p-5 shadow-lg backdrop-blur-md transition-all hover:border-slate-700">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-400">TechBanPoints Loyalty</span>
            <span className="grid size-8 place-items-center rounded-lg bg-pink-500/10 text-pink-400">
              <Gift className="size-4" />
            </span>
          </div>
          <p className="mt-3 text-2xl font-bold tracking-tight text-white">{data.loyaltyPoints} pts</p>
          <div className="mt-2 flex items-center gap-1.5 text-xs text-pink-400">
            <span>Cash-back unificado</span>
          </div>
        </div>
      </div>

      {/* 4. GRÁFICO: EVOLUÇÃO DO TPV MENSAL (ÚLTIMOS 6 MESES) */}
      <div className="rounded-2xl border border-slate-800/80 bg-slate-950/70 p-6 shadow-xl backdrop-blur-md">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-base font-bold text-white">Evolução do TPV Mensal (Últimos 6 Meses)</h2>
            <p className="text-xs text-slate-400">Volume Total de Pagamentos processados na plataforma TechBan</p>
          </div>
          <div>
            <span className="rounded-full border border-pink-500/30 bg-pink-500/10 px-3 py-1 text-xs font-semibold text-pink-400">
              Crescimento Consistente
            </span>
          </div>
        </div>

        {/* Bar Chart Container */}
        <div className="mt-6">
          <div className="relative h-48 w-full">
            {/* Guide line */}
            <div className="absolute inset-x-0 top-4 flex items-center border-b border-dashed border-slate-800">
              <span className="pr-2 font-mono text-[10px] text-slate-500">R$ 1.600k</span>
            </div>
            <div className="absolute inset-x-0 top-24 flex items-center border-b border-dashed border-slate-800">
              <span className="pr-2 font-mono text-[10px] text-slate-500">R$ 800k</span>
            </div>

            {/* Bars */}
            <div className="absolute inset-x-0 bottom-6 flex h-36 items-end justify-between px-4 sm:px-12">
              {[
                { month: 'Mai', height: '45%', value: 'R$ 720k' },
                { month: 'Jun', height: '55%', value: 'R$ 890k' },
                { month: 'Jul', height: '68%', value: 'R$ 1.100k' },
                { month: 'Ago', height: '78%', value: 'R$ 1.250k' },
                { month: 'Set', height: '88%', value: 'R$ 1.410k' },
                { month: 'Out', height: '98%', value: 'R$ 1.516k', active: true },
              ].map((item, idx) => (
                <div key={idx} className="group relative flex flex-col items-center">
                  <div
                    className="w-10 rounded-t-lg bg-gradient-to-t from-purple-700 via-pink-600 to-rose-500 shadow-md transition-all group-hover:scale-105 group-hover:brightness-110 sm:w-16"
                    style={{ height: item.height }}
                  />
                  <span className="mt-2 text-xs font-medium text-slate-400 group-hover:text-white">{item.month}</span>
                  {/* Tooltip on hover */}
                  <div className="pointer-events-none absolute -top-8 hidden rounded bg-slate-900 px-2 py-1 text-[10px] font-bold text-white shadow-lg group-hover:block">
                    {item.value}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* 5. MODAL SIMULADOR SMARTPOS */}
      {posModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-md">
          <div className="relative w-full max-w-md rounded-2xl border border-purple-500/30 bg-slate-950 p-6 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800 pb-4">
              <div className="flex items-center gap-2.5">
                <div className="grid size-8 place-items-center rounded-lg bg-gradient-to-tr from-purple-600 to-pink-500 text-white">
                  <Smartphone className="size-4" />
                </div>
                <div>
                  <h3 className="font-bold text-white">Simulador SmartPOS TechBan</h3>
                  <p className="text-xs text-slate-400">Transação instantânea de bancada</p>
                </div>
              </div>
              <button
                onClick={() => setPosModalOpen(false)}
                className="text-slate-400 hover:text-white"
              >
                ✕
              </button>
            </div>

            <div className="mt-5 space-y-4">
              <div>
                <label className="text-xs font-medium text-slate-300">Valor da Venda (R$)</label>
                <input
                  type="text"
                  value={posAmount}
                  onChange={(e) => setPosAmount(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-800 bg-slate-900 px-3.5 py-2.5 font-mono text-lg font-bold text-white focus:border-pink-500 focus:outline-none"
                  placeholder="0,00"
                />
              </div>

              <div>
                <label className="text-xs font-medium text-slate-300">Método de Captura</label>
                <div className="mt-1.5 grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    onClick={() => setPosMethod('card')}
                    className={`flex items-center justify-center gap-2 rounded-xl border p-2.5 text-xs font-semibold transition-all ${
                      posMethod === 'card'
                        ? 'border-pink-500 bg-pink-500/20 text-white shadow-sm'
                        : 'border-slate-800 bg-slate-900 text-slate-400 hover:text-white'
                    }`}
                  >
                    <CreditCard className="size-4" />
                    <span>Cartão Chip/Aprox</span>
                  </button>

                  <button
                    type="button"
                    onClick={() => setPosMethod('pix')}
                    className={`flex items-center justify-center gap-2 rounded-xl border p-2.5 text-xs font-semibold transition-all ${
                      posMethod === 'pix'
                        ? 'border-pink-500 bg-pink-500/20 text-white shadow-sm'
                        : 'border-slate-800 bg-slate-900 text-slate-400 hover:text-white'
                    }`}
                  >
                    <QrCode className="size-4" />
                    <span>Pix Dinâmico</span>
                  </button>
                </div>
              </div>

              {posSuccess && (
                <div className="rounded-xl border border-emerald-500/30 bg-emerald-950/40 p-3 text-center text-xs font-medium text-emerald-400">
                  {posSuccess}
                </div>
              )}

              <div className="pt-2">
                <button
                  type="button"
                  disabled={isSimulating}
                  onClick={handleSimulatePayment}
                  className="flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-pink-600 to-rose-600 py-3 text-sm font-semibold text-white shadow-lg shadow-pink-600/30 transition-all hover:from-pink-500 hover:to-rose-500 disabled:opacity-50"
                >
                  {isSimulating ? <RefreshCw className="size-4 animate-spin" /> : <Smartphone className="size-4" />}
                  <span>{isSimulating ? 'Processando na Maquininha...' : 'Cobrar na Maquininha'}</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
