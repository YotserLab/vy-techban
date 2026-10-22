import { useCallback, useEffect, useState } from 'react'
import { api, type Asset, type NotificationItem, type Terminal } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const assetStatuses = ['stock', 'assigned', 'active', 'returned', 'retired']
const terminalCapabilities = ['card', 'contactless', 'pix', 'qr']

export function Operations({ canWrite }: { canWrite: boolean }) {
  const [assets, setAssets] = useState<Asset[]>([])
  const [notifications, setNotifications] = useState<NotificationItem[]>([])
  const [terminals, setTerminals] = useState<Terminal[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [assetForm, setAssetForm] = useState({ kind: 'pos', serial: '', model: '' })
  const [notifForm, setNotifForm] = useState({ channel: 'email', recipient: '', subject: '', body: '' })
  const [termForm, setTermForm] = useState({ label: '', capabilities: ['card'] as string[] })
  const [capForm, setCapForm] = useState({ terminalId: '', method: 'card', amountCents: '', channel: 'physical', idempotencyKey: '' })

  const load = useCallback(async () => {
    try {
      const [a, n, t] = await Promise.all([
        api<{ assets: Asset[] }>('/api/v1/assets'),
        api<{ notifications: NotificationItem[] }>('/api/v1/notifications'),
        api<{ terminals: Terminal[] }>('/api/v1/terminals'),
      ])
      setAssets(a.assets ?? [])
      setNotifications(n.notifications ?? [])
      setTerminals(t.terminals ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const createAsset = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/assets', { method: 'POST', body: JSON.stringify(assetForm) })
      setAssetForm({ kind: 'pos', serial: '', model: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar ativo')
    }
  }

  const setStatus = (id: string, status: string) => async () => {
    try {
      await api(`/api/v1/assets/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro')
    }
  }

  const sendNotif = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/notifications', { method: 'POST', body: JSON.stringify(notifForm) })
      setNotifForm({ channel: 'email', recipient: '', subject: '', body: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao notificar')
    }
  }

  const dispatchNotifications = async () => {
    setNotice(null)
    try {
      const res = await api<{ dispatched: number }>('/api/v1/notifications/dispatch', { method: 'POST' })
      const n = res.dispatched ?? 0
      setNotice(`${n} notificaç${n === 1 ? 'ão despachada' : 'ões despachadas'}.`)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao despachar notificações')
    }
  }

  const toggleCapability = (cap: string) => {
    setTermForm((f) => ({
      ...f,
      capabilities: f.capabilities.includes(cap)
        ? f.capabilities.filter((c) => c !== cap)
        : [...f.capabilities, cap],
    }))
  }

  const createTerminal = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/terminals', {
        method: 'POST',
        body: JSON.stringify({ label: termForm.label, capabilities: termForm.capabilities }),
      })
      setTermForm({ label: '', capabilities: ['card'] })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar terminal')
    }
  }

  const capture = async (e: React.FormEvent) => {
    e.preventDefault()
    setNotice(null)
    try {
      const res = await api<{ payment: { status: string }; idempotent: boolean }>('/api/v1/captures', {
        method: 'POST',
        body: JSON.stringify({
          terminalId: capForm.terminalId || undefined,
          method: capForm.method,
          amountCents: Number(capForm.amountCents),
          channel: capForm.channel,
          idempotencyKey: capForm.idempotencyKey || undefined,
        }),
      })
      setNotice(`Captura registrada (sandbox) — pagamento ${res.payment.status}${res.idempotent ? ', idempotente' : ''}.`)
      setCapForm({ terminalId: '', method: 'card', amountCents: '', channel: 'physical', idempotencyKey: '' })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao capturar')
    }
  }

  return (
    <div className="space-y-8">
      {error && <p className="text-sm text-red-400">{error}</p>}
      {notice && <p className="text-sm text-emerald-400">{notice}</p>}

      <section>
        <h2 className="text-lg font-medium">Equipamentos e ativos</h2>
        {canWrite && (
          <form onSubmit={createAsset}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-4">
            <Select label="Tipo" value={assetForm.kind} onChange={(e) => setAssetForm({ ...assetForm, kind: e.target.value })}
              options={[
                { value: 'pos', label: 'POS' },
                { value: 'smartpos', label: 'SmartPOS' },
                { value: 'sim', label: 'SIM' },
                { value: 'paper', label: 'Bobina' },
                { value: 'charger', label: 'Carregador' },
              ]} />
            <Field label="Serial" value={assetForm.serial} onChange={(e) => setAssetForm({ ...assetForm, serial: e.target.value })} required />
            <Field label="Modelo" value={assetForm.model} onChange={(e) => setAssetForm({ ...assetForm, model: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Cadastrar</button>
            </div>
          </form>
        )}
        <div className="mt-4 space-y-2">
          {assets.map((a) => (
            <div key={a.id} className="flex items-center justify-between rounded-lg border border-slate-800 px-4 py-3 text-sm">
              <div>
                <span className="font-medium uppercase">{a.kind}</span>
                <span className="ml-3 font-mono text-slate-400">{a.serial}</span>
                {a.model && <span className="ml-3 text-slate-500">{a.model}</span>}
                <span className="ml-3 rounded bg-slate-800 px-2 py-0.5 text-xs">{a.status}</span>
              </div>
              {canWrite && (
                <div className="flex gap-1">
                  {assetStatuses.filter((s) => s !== a.status).map((s) => (
                    <button key={s} onClick={setStatus(a.id, s)}
                      className="rounded border border-slate-700 px-2 py-1 text-xs text-slate-400 hover:bg-slate-800">
                      {s}
                    </button>
                  ))}
                </div>
              )}
            </div>
          ))}
          {assets.length === 0 && <p className="text-sm text-slate-500">Nenhum ativo.</p>}
        </div>
      </section>

      <section>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-medium">Notificações</h2>
          {canWrite && (
            <button onClick={dispatchNotifications}
              className="rounded-lg border border-slate-700 px-3 py-1.5 text-sm text-slate-300 hover:bg-slate-800">
              Despachar notificações
            </button>
          )}
        </div>
        {canWrite && (
          <form onSubmit={sendNotif}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-5">
            <Select label="Canal" value={notifForm.channel} onChange={(e) => setNotifForm({ ...notifForm, channel: e.target.value })}
              options={[
                { value: 'email', label: 'E-mail' },
                { value: 'sms', label: 'SMS' },
                { value: 'push', label: 'Push' },
              ]} />
            <Field label="Destinatário" value={notifForm.recipient}
              onChange={(e) => setNotifForm({ ...notifForm, recipient: e.target.value })} required />
            <Field label="Assunto" value={notifForm.subject}
              onChange={(e) => setNotifForm({ ...notifForm, subject: e.target.value })} />
            <Field label="Mensagem" value={notifForm.body}
              onChange={(e) => setNotifForm({ ...notifForm, body: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Enviar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Canal', 'Destinatário', 'Status', 'Criado em']}
            rows={notifications.map((n) => [n.channel, n.recipient, n.status, n.createdAt.slice(0, 16)])}
            empty="Nenhuma notificação." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Terminais (POS/SmartPOS)</h2>
        {canWrite && (
          <form onSubmit={createTerminal}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Field label="Nome do terminal" value={termForm.label}
              onChange={(e) => setTermForm({ ...termForm, label: e.target.value })} required />
            <div className="text-sm">
              <span className="text-slate-400">Capacidades</span>
              <div className="mt-2 flex flex-wrap gap-3">
                {terminalCapabilities.map((cap) => (
                  <label key={cap} className="flex items-center gap-1.5 text-xs text-slate-300">
                    <input type="checkbox" checked={termForm.capabilities.includes(cap)}
                      onChange={() => toggleCapability(cap)} className="h-4 w-4 accent-emerald-600" />
                    {cap}
                  </label>
                ))}
              </div>
            </div>
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Cadastrar</button>
            </div>
          </form>
        )}
        <div className="mt-4">
          <DataTable headers={['Nome', 'Capacidades', 'Status', 'Criado em']}
            rows={terminals.map((t) => [t.label, t.capabilities, t.status, t.createdAt.slice(0, 16)])}
            empty="Nenhum terminal." />
        </div>
      </section>

      <section>
        <h2 className="text-lg font-medium">Captura de pagamento (sandbox)</h2>
        {canWrite ? (
          <form onSubmit={capture}
            className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-6">
            <Select label="Terminal" value={capForm.terminalId}
              onChange={(e) => setCapForm({ ...capForm, terminalId: e.target.value })}
              options={[{ value: '', label: 'Sem terminal' }, ...terminals.map((t) => ({ value: t.id, label: t.label }))]} />
            <Select label="Método" value={capForm.method}
              onChange={(e) => setCapForm({ ...capForm, method: e.target.value })}
              options={[
                { value: 'card', label: 'Cartão' },
                { value: 'pix', label: 'Pix' },
                { value: 'boleto', label: 'Boleto' },
              ]} />
            <Field label="Valor (centavos)" type="number" min={1} value={capForm.amountCents}
              onChange={(e) => setCapForm({ ...capForm, amountCents: e.target.value })} required />
            <Select label="Canal" value={capForm.channel}
              onChange={(e) => setCapForm({ ...capForm, channel: e.target.value })}
              options={[
                { value: 'physical', label: 'Físico' },
                { value: 'digital', label: 'Digital' },
              ]} />
            <Field label="Chave de idempotência" value={capForm.idempotencyKey}
              onChange={(e) => setCapForm({ ...capForm, idempotencyKey: e.target.value })} />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Capturar</button>
            </div>
          </form>
        ) : (
          <p className="mt-4 text-sm text-slate-500">Somente leitura.</p>
        )}
      </section>
    </div>
  )
}
