import { useCallback, useEffect, useState } from 'react'
import { api, type MaintenanceWindow, type Ref, type Setting } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

const settingKeys = [
  'brand.name', 'brand.logo_url', 'brand.primary_color', 'brand.secondary_color', 'brand.domain',
  'locale.language', 'locale.currency', 'locale.timezone', 'locale.date_format',
  'config.support_email', 'config.support_phone', 'whitelabel.tagline', 'whitelabel.footer',
]

const refKinds = [
  { kind: 'brand', label: 'Marcas' },
  { kind: 'arrangement', label: 'Arranjos' },
  { kind: 'bank', label: 'Bancos' },
  { kind: 'acquirer', label: 'Adquirentes' },
  { kind: 'mcc', label: 'MCCs' },
]

const metaText = (meta: unknown): string => {
  if (meta == null || meta === '') return '—'
  return typeof meta === 'string' ? meta : JSON.stringify(meta)
}

function RefsCatalog({ canWrite }: { canWrite: boolean }) {
  const [kind, setKind] = useState('brand')
  const [items, setItems] = useState<Ref[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ code: '', name: '', meta: '' })

  const load = useCallback(async (k: string) => {
    try {
      const data = await api<{ items: Ref[] }>(`/api/v1/refs/${k}`)
      setItems(data.items ?? [])
      setError(null)
    } catch (err) {
      setItems([])
      setError(err instanceof Error ? err.message : 'Erro ao carregar referências')
    }
  }, [])

  useEffect(() => { load(kind) }, [kind, load])

  const create = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      let meta: unknown
      if (form.meta.trim()) {
        try {
          meta = JSON.parse(form.meta)
        } catch {
          meta = form.meta
        }
      }
      await api(`/api/v1/refs/${kind}`, {
        method: 'POST',
        body: JSON.stringify({ code: form.code, name: form.name, ...(meta !== undefined ? { meta } : {}) }),
      })
      setForm({ code: '', name: '', meta: '' })
      await load(kind)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar referência')
    }
  }

  const toggle = (ref: Ref) => async () => {
    try {
      await api(`/api/v1/refs/${kind}/${ref.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ active: !ref.active }),
      })
      await load(kind)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao atualizar referência')
    }
  }

  return (
    <section>
      <h2 className="text-lg font-medium">Catálogo de referências</h2>
      <p className="mt-1 text-sm text-slate-400">
        Tabelas de apoio usadas por pagamentos e cadastros (bandeiras, arranjos, bancos, adquirentes e MCCs).
      </p>
      <div className="mt-4 flex gap-2 border-b border-slate-800">
        {refKinds.map((k) => (
          <button key={k.kind} onClick={() => setKind(k.kind)}
            className={`px-3 py-2 text-sm font-medium transition ${
              kind === k.kind
                ? 'border-b-2 border-emerald-500 text-emerald-400'
                : 'text-slate-400 hover:text-slate-200'
            }`}>
            {k.label}
          </button>
        ))}
      </div>
      {error && <p className="mt-3 text-sm text-red-400">{error}</p>}
      {canWrite && (
        <form onSubmit={create}
          className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-4">
          <Field label="Código" value={form.code}
            onChange={(e) => setForm({ ...form, code: e.target.value })} required />
          <Field label="Nome" value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })} required />
          <Field label="Meta (JSON, opcional)" value={form.meta}
            onChange={(e) => setForm({ ...form, meta: e.target.value })} />
          <div className="flex items-end">
            <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Adicionar</button>
          </div>
        </form>
      )}
      <div className="mt-4">
        <DataTable headers={['Código', 'Nome', 'Meta', 'Status', 'Criado em', ...(canWrite ? ['Ações'] : [])]}
          rows={items.map((r) => [
            <span className="font-mono text-xs">{r.code}</span>,
            r.name,
            <span className="font-mono text-xs text-slate-400">{metaText(r.meta)}</span>,
            <span className={`rounded px-2 py-0.5 text-xs ${r.active ? 'bg-emerald-900/60 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
              {r.active ? 'ativo' : 'inativo'}
            </span>,
            r.createdAt?.slice(0, 16) ?? '—',
            ...(canWrite
              ? [
                  <button onClick={toggle(r)}
                    className="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800">
                    {r.active ? 'Desativar' : 'Ativar'}
                  </button>,
                ]
              : []),
          ])}
          empty="Nenhum item nesta referência." />
      </div>
    </section>
  )
}

function MaintenanceSection({ canWrite }: { canWrite: boolean }) {
  const [windows, setWindows] = useState<MaintenanceWindow[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ title: '', startsAt: '', endsAt: '' })

  const load = useCallback(async () => {
    try {
      const data = await api<{ windows: MaintenanceWindow[] }>('/api/v1/maintenance')
      setWindows(data.windows ?? [])
      setError(null)
    } catch (err) {
      setWindows([])
      setError(err instanceof Error ? err.message : 'Erro ao carregar janelas de manutenção')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const create = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/maintenance', {
        method: 'POST',
        body: JSON.stringify({
          title: form.title,
          startsAt: new Date(form.startsAt).toISOString(),
          endsAt: new Date(form.endsAt).toISOString(),
        }),
      })
      setForm({ title: '', startsAt: '', endsAt: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar janela')
    }
  }

  const close = (id: string) => async () => {
    try {
      await api(`/api/v1/maintenance/${id}/close`, { method: 'POST' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao encerrar janela')
    }
  }

  return (
    <section>
      <h2 className="text-lg font-medium">Janelas de manutenção</h2>
      <p className="mt-1 text-sm text-slate-400">
        Janelas programadas são exibidas no status da plataforma enquanto estiverem ativas.
      </p>
      {error && <p className="mt-3 text-sm text-red-400">{error}</p>}
      {canWrite && (
        <form onSubmit={create}
          className="mt-4 grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-4">
          <Field label="Título" value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })} required />
          <Field label="Início" type="datetime-local" value={form.startsAt}
            onChange={(e) => setForm({ ...form, startsAt: e.target.value })} required />
          <Field label="Fim" type="datetime-local" value={form.endsAt}
            onChange={(e) => setForm({ ...form, endsAt: e.target.value })} required />
          <div className="flex items-end">
            <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Agendar</button>
          </div>
        </form>
      )}
      <div className="mt-4">
        <DataTable headers={['Título', 'Início', 'Fim', 'Status', 'Criado em', ...(canWrite ? ['Ações'] : [])]}
          rows={windows.map((w) => [
            w.title,
            w.startsAt?.slice(0, 16).replace('T', ' ') ?? '—',
            w.endsAt?.slice(0, 16).replace('T', ' ') ?? '—',
            w.status ?? '—',
            w.createdAt?.slice(0, 16) ?? '—',
            ...(canWrite
              ? [
                  w.status !== 'closed'
                    ? (
                        <button onClick={close(w.id)}
                          className="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800">
                          Encerrar
                        </button>
                      )
                    : '—',
                ]
              : []),
          ])}
          empty="Nenhuma janela de manutenção." />
      </div>
    </section>
  )
}

export function Settings({ canWrite }: { canWrite: boolean }) {
  const [settings, setSettings] = useState<Setting[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ key: 'brand.name', value: '' })

  const load = useCallback(async () => {
    try {
      const data = await api<{ settings: Setting[] }>('/api/v1/settings')
      setSettings(data.settings ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [])

  useEffect(() => { load() }, [load])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/settings', { method: 'POST', body: JSON.stringify(form) })
      setForm({ ...form, value: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao salvar')
    }
  }

  return (
    <div className="space-y-8">
      <div className="space-y-6">
        <p className="text-sm text-slate-400">
          Configurações do provider: marca, white-label e parâmetros de localidade. Cada alteração é versionada e auditada.
        </p>
        {error && <p className="text-sm text-red-400">{error}</p>}
        {canWrite && (
          <form onSubmit={submit}
            className="grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-3">
            <Select label="Chave" value={form.key} onChange={(e) => setForm({ ...form, key: e.target.value })}
              options={settingKeys.map((k) => ({ value: k, label: k }))} />
            <Field label="Valor" value={form.value} onChange={(e) => setForm({ ...form, value: e.target.value })} required />
            <div className="flex items-end">
              <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">Salvar</button>
            </div>
          </form>
        )}
        <DataTable headers={['Chave', 'Valor', 'Versão', 'Atualizado']}
          rows={settings.map((s) => [s.key, s.value.length > 40 ? s.value.slice(0, 40) + '…' : s.value, `v${s.version}`, s.updatedAt.slice(0, 16)])}
          empty="Nenhuma configuração." />
      </div>
      <RefsCatalog canWrite={canWrite} />
      <MaintenanceSection canWrite={canWrite} />
    </div>
  )
}
