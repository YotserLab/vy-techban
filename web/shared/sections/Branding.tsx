import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type Ref, type Setting } from '@shared/lib/api'
import { applyBrand, resetBrand, type BrandConfig } from '@shared/lib/brand'
import { useBrand } from '@shared/components/BrandProvider'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'

// O preview usa estilos inline derivados do rascunho (draft), sem efeitos
// colaterais no documento. O botão "Aplicar ao app" propaga o rascunho para
// a interface real via applyBrand (sidebar/topbar mudam na hora); "Reverter"
// restaura a marca persistida do tenant com resetBrand + applyBrand.

type SettingRow = Setting & { ownerKind?: string; ownerId?: string; updatedBy?: string }

type Group = 'identity' | 'locale' | 'support'

type Draft = {
  name: string
  logoUrl: string
  primaryColor: string
  secondaryColor: string
  domain: string
  faviconUrl: string
  tagline: string
  footer: string
  theme: string
  language: string
  currency: string
  timezone: string
  dateFormat: string
  country: string
  supportEmail: string
  supportPhone: string
  tariffLevel: string
}

const DEFAULT_DRAFT: Draft = {
  name: '',
  logoUrl: '',
  primaryColor: '#f0a840',
  secondaryColor: '#3dd68c',
  domain: '',
  faviconUrl: '',
  tagline: '',
  footer: '',
  theme: 'dark',
  language: 'pt-BR',
  currency: 'BRL',
  timezone: 'America/Sao_Paulo',
  dateFormat: 'dd/MM/yyyy',
  country: 'BR',
  supportEmail: '',
  supportPhone: '',
  tariffLevel: '1',
}

// Closed catalog on the backend — only these keys are accepted by
// POST /api/v1/settings (whitelabel-service domain.allowedSettingKeys).
const settingFields: { key: string; field: keyof Draft; group: Group }[] = [
  { key: 'brand.name', field: 'name', group: 'identity' },
  { key: 'brand.logo_url', field: 'logoUrl', group: 'identity' },
  { key: 'brand.primary_color', field: 'primaryColor', group: 'identity' },
  { key: 'brand.secondary_color', field: 'secondaryColor', group: 'identity' },
  { key: 'brand.domain', field: 'domain', group: 'identity' },
  { key: 'brand.favicon_url', field: 'faviconUrl', group: 'identity' },
  { key: 'whitelabel.tagline', field: 'tagline', group: 'identity' },
  { key: 'whitelabel.footer', field: 'footer', group: 'identity' },
  { key: 'whitelabel.theme', field: 'theme', group: 'identity' },
  { key: 'locale.language', field: 'language', group: 'locale' },
  { key: 'locale.currency', field: 'currency', group: 'locale' },
  { key: 'locale.timezone', field: 'timezone', group: 'locale' },
  { key: 'locale.date_format', field: 'dateFormat', group: 'locale' },
  { key: 'locale.country', field: 'country', group: 'locale' },
  { key: 'config.support_email', field: 'supportEmail', group: 'support' },
  { key: 'config.support_phone', field: 'supportPhone', group: 'support' },
  { key: 'config.default_tariff_level', field: 'tariffLevel', group: 'support' },
]

const HISTORY_LIMIT = 25

const languageOptions = [
  { value: 'pt-BR', label: 'Português (Brasil)' },
  { value: 'en-US', label: 'English (US)' },
  { value: 'es-ES', label: 'Español' },
]
const currencyOptions = [
  { value: 'BRL', label: 'BRL — Real' },
  { value: 'USD', label: 'USD — Dólar' },
  { value: 'EUR', label: 'EUR — Euro' },
]
const timezoneOptions = [
  { value: 'America/Sao_Paulo', label: 'America/Sao_Paulo (GMT-3)' },
  { value: 'America/Fortaleza', label: 'America/Fortaleza (GMT-3)' },
  { value: 'America/Manaus', label: 'America/Manaus (GMT-4)' },
  { value: 'America/Belem', label: 'America/Belem (GMT-3)' },
  { value: 'America/New_York', label: 'America/New_York (GMT-5)' },
  { value: 'Europe/Lisbon', label: 'Europe/Lisbon (GMT+0)' },
  { value: 'Europe/Madrid', label: 'Europe/Madrid (GMT+1)' },
  { value: 'UTC', label: 'UTC' },
]
const dateFormatOptions = [
  { value: 'dd/MM/yyyy', label: 'dd/MM/yyyy' },
  { value: 'dd-MM-yyyy', label: 'dd-MM-yyyy' },
  { value: 'MM/dd/yyyy', label: 'MM/dd/yyyy' },
  { value: 'yyyy-MM-dd', label: 'yyyy-MM-dd' },
]
const countryOptions = [
  { value: 'BR', label: 'Brasil' },
  { value: 'PT', label: 'Portugal' },
  { value: 'US', label: 'Estados Unidos' },
  { value: 'ES', label: 'Espanha' },
]
const themeOptions = [
  { value: 'dark', label: 'Escuro' },
  { value: 'light', label: 'Claro' },
]
const tariffOptions = [
  { value: '1', label: 'Nível 1' },
  { value: '2', label: 'Nível 2' },
  { value: '3', label: 'Nível 3' },
]

const inputCls =
  'w-full rounded-lg border border-ink-600 bg-ink-950 px-3 py-2 text-sm text-fg-100 placeholder:text-fg-600 outline-none transition-colors focus:border-acc-400/70 disabled:cursor-not-allowed disabled:opacity-50'

const isHex = (v: string) => /^#[0-9a-fA-F]{6}$/.test(v.trim())
const hexOr = (v: string, fallback: string) => (isHex(v) ? v.trim() : fallback)

const fmtDate = (iso?: string) => {
  if (!iso) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime())
    ? '—'
    : d.toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
}

const truncate = (v: string, n = 48) => (v.length > n ? `${v.slice(0, n)}…` : v)

const metaText = (meta: unknown): string => {
  if (meta == null || meta === '') return '—'
  return typeof meta === 'string' ? truncate(meta) : truncate(JSON.stringify(meta))
}

// Keeps a stored value selectable even when it is not part of the curated list.
const withCurrent = (options: { value: string; label: string }[], current: string) =>
  current && !options.some((o) => o.value === current)
    ? [...options, { value: current, label: current }]
    : options

const draftFrom = (settings: SettingRow[]): Draft => {
  const latest = new Map<string, SettingRow>()
  for (const s of settings) {
    const cur = latest.get(s.key)
    if (!cur || s.version > cur.version) latest.set(s.key, s)
  }
  const draft = { ...DEFAULT_DRAFT }
  for (const { key, field } of settingFields) {
    const row = latest.get(key)
    if (row) draft[field] = row.value
  }
  return draft
}

const errorMessage = (err: unknown, fallback: string) =>
  err instanceof Error ? err.message : fallback

// Maps the draft fields onto the runtime BrandConfig — same key mapping
// as brand.ts KEY_MAP, with empty strings normalized to undefined so
// applyBrand only overrides what the draft actually defines.
const toBrandConfig = (d: Draft): BrandConfig => ({
  name: d.name.trim() || undefined,
  logoUrl: d.logoUrl.trim() || undefined,
  primaryColor: d.primaryColor.trim() || undefined,
  secondaryColor: d.secondaryColor.trim() || undefined,
  domain: d.domain.trim() || undefined,
  faviconUrl: d.faviconUrl.trim() || undefined,
  tagline: d.tagline.trim() || undefined,
  footer: d.footer.trim() || undefined,
  theme: d.theme || undefined,
  language: d.language || undefined,
  currency: d.currency || undefined,
  timezone: d.timezone || undefined,
})

function ColorField({
  label,
  value,
  disabled,
  onChange,
}: {
  label: string
  value: string
  disabled?: boolean
  onChange: (v: string) => void
}) {
  return (
    <label className="block text-sm">
      <span className="text-[13px] text-fg-500">{label}</span>
      <span className="mt-1.5 flex items-center gap-2">
        <input
          type="color"
          value={hexOr(value, '#000000')}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          className="h-10 w-14 shrink-0 cursor-pointer rounded-lg border border-ink-600 bg-ink-950 p-1 disabled:cursor-not-allowed disabled:opacity-50"
        />
        <input
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          placeholder="#f0a840"
          spellCheck={false}
          className={`${inputCls} font-mono`}
        />
      </span>
    </label>
  )
}

function BrandPreview({ draft }: { draft: Draft }) {
  const [logoOk, setLogoOk] = useState(true)
  useEffect(() => setLogoOk(true), [draft.logoUrl])

  // Marca persistida do tenant (via BrandProvider) — restaurada ao reverter.
  const tenantBrand = useBrand()
  // appliedSig holds the JSON signature of the config currently applied to
  // the document; null means no live preview is active.
  const [appliedSig, setAppliedSig] = useState<string | null>(null)
  const draftSig = JSON.stringify(toBrandConfig(draft))
  const applied = appliedSig !== null
  const dirty = applied && appliedSig !== draftSig

  const appliedRef = useRef(applied)
  const tenantBrandRef = useRef(tenantBrand)
  useEffect(() => {
    appliedRef.current = applied
    tenantBrandRef.current = tenantBrand
  })
  // Leaving the section with a preview active would leak the draft brand to
  // the whole channel with no way to revert — restore on unmount.
  useEffect(() => () => {
    if (appliedRef.current) {
      resetBrand()
      applyBrand(tenantBrandRef.current)
    }
  }, [])

  const apply = () => {
    applyBrand(toBrandConfig(draft))
    setAppliedSig(draftSig)
  }

  const revert = () => {
    resetBrand()
    applyBrand(tenantBrand)
    setAppliedSig(null)
  }

  const primary = hexOr(draft.primaryColor, '#f0a840')
  const secondary = hexOr(draft.secondaryColor, '#3dd68c')
  const name = draft.name.trim() || 'Sua Marca'
  const initial = name.charAt(0).toUpperCase()

  return (
    <aside className="self-start space-y-3 lg:sticky lg:top-6">
      <div>
        <h2 className="text-lg font-medium">Preview ao vivo</h2>
        <p className="mt-1 text-sm text-fg-500">
          Simulação do portal do parceiro com a identidade do rascunho — atualiza conforme você digita.
          “Aplicar ao app” propaga as cores para a interface real sem salvar nada.
        </p>
      </div>
      <div className="overflow-hidden rounded-xl border border-ink-700 bg-ink-950 shadow-2xl">
        <div className="flex min-h-[360px]">
          {/* mini sidebar */}
          <div className="flex w-36 shrink-0 flex-col gap-1 border-r border-ink-800 bg-ink-900 p-3">
            <div className="mb-3 flex items-center gap-2">
              {draft.logoUrl.trim() && logoOk ? (
                <img
                  key={draft.logoUrl}
                  src={draft.logoUrl}
                  alt=""
                  onError={() => setLogoOk(false)}
                  className="size-8 shrink-0 rounded-lg object-cover"
                />
              ) : (
                <span
                  className="flex size-8 shrink-0 items-center justify-center rounded-lg text-sm font-bold"
                  style={{ background: primary, color: '#0b0e14' }}
                >
                  {initial}
                </span>
              )}
              <span className="truncate text-xs font-semibold text-fg-100">{name}</span>
            </div>
            {['Visão geral', 'Pagamentos', 'Recebíveis', 'Cadastro'].map((label, i) => (
              <span
                key={label}
                className="rounded-md px-2 py-1.5 text-[11px]"
                style={
                  i === 0
                    ? { background: `color-mix(in srgb, ${primary} 16%, transparent)`, color: primary }
                    : { color: '#6b7488' }
                }
              >
                {label}
              </span>
            ))}
          </div>
          {/* content */}
          <div className="flex min-w-0 flex-1 flex-col">
            <div className="flex items-center justify-between border-b border-ink-800 px-4 py-2.5">
              <span className="truncate text-xs text-fg-500">
                {draft.domain.trim() || 'portal.parceiro.com'}
              </span>
              <span
                className="flex size-6 items-center justify-center rounded-full text-[10px] font-bold"
                style={{ background: `color-mix(in srgb, ${secondary} 25%, transparent)`, color: secondary }}
              >
                {initial}
              </span>
            </div>
            <div className="grid flex-1 grid-cols-2 gap-3 p-4">
              {[
                { label: 'TPV hoje', value: 'R$ 48,2 mil' },
                { label: 'A receber', value: 'R$ 12,7 mil' },
              ].map((kpi) => (
                <div key={kpi.label} className="rounded-lg border border-ink-800 bg-ink-900 p-3">
                  <p className="text-[10px] uppercase tracking-wide text-fg-600">{kpi.label}</p>
                  <p className="mt-1 font-mono text-sm font-semibold" style={{ color: secondary }}>
                    {kpi.value}
                  </p>
                </div>
              ))}
              <div className="col-span-2">
                <span
                  className="inline-block rounded-lg px-3 py-1.5 text-xs font-semibold"
                  style={{ background: primary, color: '#0b0e14' }}
                >
                  Nova cobrança
                </span>
              </div>
            </div>
            <div className="border-t border-ink-800 px-4 py-2">
              <p className="truncate text-[10px] text-fg-600">
                {draft.footer.trim() || draft.tagline.trim() || 'Powered by VY TechBan'}
              </p>
            </div>
          </div>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={apply}
          className="rounded-lg bg-acc-400 px-3 py-1.5 text-xs font-medium text-ink-950 transition-colors hover:bg-acc-300">
          Aplicar ao app
        </button>
        {applied && (
          <button type="button" onClick={revert}
            className="rounded-lg border border-ink-600 px-3 py-1.5 text-xs text-fg-300 transition-colors hover:bg-ink-800 hover:text-fg-100">
            Reverter
          </button>
        )}
        {applied && !dirty && (
          <span className="rounded-full border border-ok-400/30 bg-ok-400/10 px-2 py-0.5 text-[11px] font-medium text-ok-400">
            preview ativo
          </span>
        )}
        {applied && dirty && (
          <span className="rounded-full border border-warn-400/30 bg-warn-400/10 px-2 py-0.5 text-[11px] font-medium text-warn-400">
            rascunho alterado — aplique novamente
          </span>
        )}
      </div>
      <p className="text-xs text-fg-600">
        {draft.tagline.trim() ? `“${draft.tagline.trim()}”` : 'Defina uma tagline em whitelabel.tagline.'}
      </p>
    </aside>
  )
}

function BrandRefs({ canWrite }: { canWrite: boolean }) {
  const [items, setItems] = useState<Ref[]>([])
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [form, setForm] = useState({ code: '', name: '', meta: '' })

  const load = useCallback(async () => {
    try {
      const data = await api<{ refs: Ref[] }>('/api/v1/refs/brand')
      setItems(data.refs ?? [])
      setError(null)
    } catch (err) {
      setItems([])
      setError(errorMessage(err, 'Erro ao carregar marcas'))
    }
  }, [])

  useEffect(() => { load() }, [load])

  const create = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      // meta é string crua — o backend não valida JSON (router.go).
      await api('/api/v1/refs/brand', {
        method: 'POST',
        body: JSON.stringify({ code: form.code, name: form.name, meta: form.meta }),
      })
      setForm({ code: '', name: '', meta: '' })
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Erro ao criar marca'))
    } finally {
      setBusy(false)
    }
  }

  const toggle = (ref: Ref) => async () => {
    try {
      await api(`/api/v1/refs/brand/${ref.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ active: !ref.active }),
      })
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Erro ao atualizar marca'))
    }
  }

  return (
    <section>
      <h2 className="text-lg font-medium">Marcas (bandeiras)</h2>
      <p className="mt-1 text-sm text-fg-500">
        Catálogo de bandeiras de cartão aceitas pelo provider (refs kind=brand).
      </p>
      {error && <p className="mt-3 text-sm text-bad-400">{error}</p>}
      {canWrite && (
        <form
          onSubmit={create}
          className="mt-4 grid gap-4 rounded-xl border border-ink-700 bg-ink-900/50 p-5 sm:grid-cols-2 lg:grid-cols-4"
        >
          <Field label="Código" value={form.code} disabled={busy} required
            onChange={(e) => setForm({ ...form, code: e.target.value })}
            placeholder="visa" />
          <Field label="Nome" value={form.name} disabled={busy} required
            onChange={(e) => setForm({ ...form, name: e.target.value })}
            placeholder="Visa" />
          <Field label="Meta (opcional)" value={form.meta} disabled={busy}
            onChange={(e) => setForm({ ...form, meta: e.target.value })}
            placeholder='{"debit":true,"credit":true}' />
          <div className="flex items-end">
            <button disabled={busy}
              className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300 disabled:opacity-50">
              Adicionar
            </button>
          </div>
        </form>
      )}
      <div className="mt-4">
        <DataTable
          headers={['Código', 'Nome', 'Meta', 'Status', 'Criado em', ...(canWrite ? ['Ações'] : [])]}
          rows={items.map((r) => [
            <span className="font-mono text-xs">{r.code}</span>,
            r.name,
            <span className="font-mono text-xs text-fg-500">{metaText(r.meta)}</span>,
            <span className={`rounded px-2 py-0.5 text-xs ${r.active ? 'bg-ok-400/10 text-ok-400' : 'bg-ink-800 text-fg-500'}`}>
              {r.active ? 'ativo' : 'inativo'}
            </span>,
            fmtDate(r.createdAt),
            ...(canWrite
              ? [
                  <button onClick={toggle(r)}
                    className="rounded border border-ink-600 px-2 py-1 text-xs text-fg-300 hover:bg-ink-800">
                    {r.active ? 'Desativar' : 'Ativar'}
                  </button>,
                ]
              : []),
          ])}
          empty="Nenhuma marca cadastrada."
        />
      </div>
    </section>
  )
}

export function Branding({ canWrite }: { canWrite: boolean }) {
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [savingGroup, setSavingGroup] = useState<Group | null>(null)
  const [draft, setDraft] = useState<Draft>(DEFAULT_DRAFT)
  const [original, setOriginal] = useState<Draft>(DEFAULT_DRAFT)
  const [hasSettings, setHasSettings] = useState(false)
  const [history, setHistory] = useState<SettingRow[]>([])

  const load = useCallback(async () => {
    try {
      const data = await api<{ settings: SettingRow[] }>('/api/v1/settings')
      const rows = data.settings ?? []
      const seeded = draftFrom(rows)
      setDraft(seeded)
      setOriginal(seeded)
      setHasSettings(rows.length > 0)
      setError(null)

      // history requires a valid key param — fetch per persisted key and merge.
      const keys = [...new Set(rows.map((s) => s.key))]
      const results = await Promise.allSettled(
        keys.map((k) =>
          api<{ history: SettingRow[] }>(`/api/v1/settings/history?key=${encodeURIComponent(k)}`),
        ),
      )
      const hist = results.flatMap((r) => (r.status === 'fulfilled' ? (r.value.history ?? []) : []))
      hist.sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))
      setHistory(hist.slice(0, HISTORY_LIMIT))
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 403
          ? 'Seu perfil não tem o escopo settings:read — peça a um administrador para liberar o acesso às configurações de marca.'
          : `Não foi possível carregar as configurações de marca: ${errorMessage(err, 'erro desconhecido')}`,
      )
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { load() }, [load])

  const changedFor = (group: Group) =>
    settingFields.filter(({ group: g, field }) => g === group && draft[field] !== original[field])

  const save = async (group: Group) => {
    const changed = changedFor(group)
    if (changed.length === 0) return
    setSavingGroup(group)
    setSaveError(null)
    setNotice(null)
    const failed: string[] = []
    for (const { key, field } of changed) {
      try {
        await api('/api/v1/settings', {
          method: 'POST',
          body: JSON.stringify({ key, value: draft[field] }),
        })
      } catch (err) {
        failed.push(key)
        setSaveError(
          err instanceof ApiError && err.status === 403
            ? 'Sem escopo settings:write — suas alterações não foram salvas.'
            : `Falha ao salvar ${key}: ${errorMessage(err, 'erro desconhecido')}`,
        )
      }
    }
    await load()
    setSavingGroup(null)
    const saved = changed.length - failed.length
    if (saved > 0) {
      setNotice(
        failed.length === 0
          ? `${saved} ${saved === 1 ? 'alteração salva' : 'alterações salvas'} (nova versão registrada no histórico).`
          : `${saved} salvas, ${failed.length} falharam: ${failed.join(', ')}`,
      )
    }
  }

  const patch = (field: keyof Draft) => (v: string) =>
    setDraft((d) => ({ ...d, [field]: v }))

  const disabled = !canWrite || savingGroup !== null

  const saveBar = (group: Group) => {
    if (!canWrite) return null
    const n = changedFor(group).length
    return (
      <div className="mt-5 flex items-center justify-between gap-3">
        <span className="text-xs text-fg-600">
          {n > 0 ? `${n} ${n === 1 ? 'campo alterado' : 'campos alterados'} neste bloco` : 'Nenhuma alteração pendente'}
        </span>
        <button
          onClick={() => save(group)}
          disabled={n === 0 || savingGroup !== null}
          className="rounded-lg bg-acc-400 px-4 py-2 text-sm font-medium text-ink-950 hover:bg-acc-300 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {savingGroup === group ? 'Salvando…' : 'Salvar alterações'}
        </button>
      </div>
    )
  }

  if (loading) {
    return <p className="text-sm text-fg-500">Carregando configurações de marca…</p>
  }

  if (error) {
    return (
      <div className="rounded-xl border border-bad-400/30 bg-bad-400/10 p-5">
        <p className="text-sm text-bad-400">{error}</p>
        <button onClick={load}
          className="mt-3 rounded-lg border border-ink-600 px-3 py-1.5 text-sm text-fg-300 hover:bg-ink-800">
          Tentar novamente
        </button>
      </div>
    )
  }

  return (
    <div className="space-y-8">
      {!canWrite && (
        <p className="rounded-lg border border-warn-400/30 bg-warn-400/10 px-4 py-2.5 text-sm text-warn-400">
          Acesso somente leitura — o escopo settings:write é necessário para editar marca, localidade e catálogos.
        </p>
      )}
      {!hasSettings && (
        <p className="rounded-lg border border-info-400/30 bg-info-400/10 px-4 py-2.5 text-sm text-info-400">
          Nenhuma configuração salva ainda — os campos exibem os padrões da plataforma.
        </p>
      )}
      {notice && (
        <p className="rounded-lg border border-ok-400/30 bg-ok-400/10 px-4 py-2.5 text-sm text-ok-400">{notice}</p>
      )}
      {saveError && (
        <p className="rounded-lg border border-bad-400/30 bg-bad-400/10 px-4 py-2.5 text-sm text-bad-400">{saveError}</p>
      )}

      <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_380px]">
        <div className="space-y-8">
          <section className="rounded-xl border border-ink-700 bg-ink-900/50 p-5">
            <h2 className="text-lg font-medium">Identidade da marca</h2>
            <p className="mt-1 text-sm text-fg-500">
              Nome, logotipo, cores e domínio exibidos no portal e nos materiais do parceiro (brand.*, whitelabel.*).
            </p>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <Field label="Nome da marca" value={draft.name} disabled={disabled}
                onChange={(e) => patch('name')(e.target.value)} placeholder="Acme Pay" />
              <Field label="Domínio do portal" value={draft.domain} disabled={disabled}
                onChange={(e) => patch('domain')(e.target.value)} placeholder="portal.acme.com" />
              <Field label="URL do logotipo" value={draft.logoUrl} disabled={disabled}
                onChange={(e) => patch('logoUrl')(e.target.value)} placeholder="https://cdn.acme.com/logo.svg" />
              <Field label="URL do favicon" value={draft.faviconUrl} disabled={disabled}
                onChange={(e) => patch('faviconUrl')(e.target.value)} placeholder="https://cdn.acme.com/favicon.ico" />
              <ColorField label="Cor primária" value={draft.primaryColor} disabled={disabled}
                onChange={patch('primaryColor')} />
              <ColorField label="Cor secundária" value={draft.secondaryColor} disabled={disabled}
                onChange={patch('secondaryColor')} />
              <Field label="Tagline" value={draft.tagline} disabled={disabled}
                onChange={(e) => patch('tagline')(e.target.value)} placeholder="Pagamentos sem fricção" />
              <Select label="Tema do portal" value={draft.theme} disabled={disabled}
                onChange={(e) => patch('theme')(e.target.value)}
                options={withCurrent(themeOptions, draft.theme)} />
              <div className="sm:col-span-2">
                <Field label="Rodapé" value={draft.footer} disabled={disabled}
                  onChange={(e) => patch('footer')(e.target.value)}
                  placeholder="© 2025 Acme Pay — CNPJ 00.000.000/0001-00" />
              </div>
            </div>
            {saveBar('identity')}
          </section>

          <section className="rounded-xl border border-ink-700 bg-ink-900/50 p-5">
            <h2 className="text-lg font-medium">Localidade</h2>
            <p className="mt-1 text-sm text-fg-500">
              Idioma, moeda, fuso e formatos usados nas telas e relatórios do parceiro (locale.*).
            </p>
            <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <Select label="Idioma" value={draft.language} disabled={disabled}
                onChange={(e) => patch('language')(e.target.value)}
                options={withCurrent(languageOptions, draft.language)} />
              <Select label="Moeda" value={draft.currency} disabled={disabled}
                onChange={(e) => patch('currency')(e.target.value)}
                options={withCurrent(currencyOptions, draft.currency)} />
              <Select label="Fuso horário" value={draft.timezone} disabled={disabled}
                onChange={(e) => patch('timezone')(e.target.value)}
                options={withCurrent(timezoneOptions, draft.timezone)} />
              <Select label="Formato de data" value={draft.dateFormat} disabled={disabled}
                onChange={(e) => patch('dateFormat')(e.target.value)}
                options={withCurrent(dateFormatOptions, draft.dateFormat)} />
              <Select label="País" value={draft.country} disabled={disabled}
                onChange={(e) => patch('country')(e.target.value)}
                options={withCurrent(countryOptions, draft.country)} />
            </div>
            {saveBar('locale')}
          </section>

          <section className="rounded-xl border border-ink-700 bg-ink-900/50 p-5">
            <h2 className="text-lg font-medium">Suporte</h2>
            <p className="mt-1 text-sm text-fg-500">
              Canais exibidos ao parceiro e nível tarifário padrão (config.*).
            </p>
            <div className="mt-4 grid gap-4 sm:grid-cols-3">
              <Field label="E-mail de suporte" type="email" value={draft.supportEmail} disabled={disabled}
                onChange={(e) => patch('supportEmail')(e.target.value)} placeholder="suporte@acme.com" />
              <Field label="Telefone de suporte" value={draft.supportPhone} disabled={disabled}
                onChange={(e) => patch('supportPhone')(e.target.value)} placeholder="+55 11 4000-0000" />
              <Select label="Nível tarifário padrão" value={draft.tariffLevel} disabled={disabled}
                onChange={(e) => patch('tariffLevel')(e.target.value)}
                options={withCurrent(tariffOptions, draft.tariffLevel)} />
            </div>
            {saveBar('support')}
          </section>
        </div>

        <BrandPreview draft={draft} />
      </div>

      <BrandRefs canWrite={canWrite} />

      <details className="rounded-xl border border-ink-700 bg-ink-900/50">
        <summary className="cursor-pointer select-none px-5 py-4 text-sm font-medium text-fg-300 hover:text-fg-100">
          Histórico de alterações
          <span className="ml-2 text-xs font-normal text-fg-600">
            últimas {history.length} versões — trilha de auditoria (settings:read)
          </span>
        </summary>
        <div className="px-5 pb-5">
          <DataTable
            headers={['Chave', 'Versão', 'Valor', 'Atualizado por', 'Data']}
            rows={history.map((h) => [
              <span className="font-mono text-xs">{h.key}</span>,
              <span className="font-mono text-xs text-fg-500">v{h.version}</span>,
              <span className="font-mono text-xs text-fg-300">{truncate(h.value)}</span>,
              <span className="font-mono text-xs text-fg-500">{h.updatedBy ?? '—'}</span>,
              fmtDate(h.updatedAt),
            ])}
            empty="Nenhuma versão registrada ainda."
          />
        </div>
      </details>
    </div>
  )
}
