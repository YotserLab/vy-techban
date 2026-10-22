import { useCallback, useEffect, useState } from 'react'
import { api, type Person } from '@shared/lib/api'
import { DataTable } from '@shared/components/DataTable'
import { Field, Select } from '@shared/components/Field'
import { SearchField } from '@shared/components/SearchField'
import { useDebouncedValue } from '@shared/lib/useDebouncedValue'

export function Directory({ canWrite }: { canWrite: boolean }) {
  const [persons, setPersons] = useState<Person[]>([])
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState({ kind: 'PJ', name: '', document: '', email: '' })
  const [q, setQ] = useState('')
  const debouncedQ = useDebouncedValue(q)

  const load = useCallback(async () => {
    try {
      const qs = debouncedQ ? `?q=${encodeURIComponent(debouncedQ)}` : ''
      const data = await api<{ persons: Person[] }>(`/api/v1/persons${qs}`)
      setPersons(data.persons ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao carregar')
    }
  }, [debouncedQ])

  useEffect(() => { load() }, [load])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await api('/api/v1/persons', {
        method: 'POST',
        body: JSON.stringify({
          kind: form.kind,
          name: form.name,
          document: form.document,
          email: form.email || undefined,
        }),
      })
      setForm({ kind: 'PJ', name: '', document: '', email: '' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro ao criar')
    }
  }

  return (
    <div className="space-y-6">
      {canWrite && (
        <form onSubmit={submit} className="grid gap-4 rounded-xl border border-slate-800 bg-slate-900/50 p-5 sm:grid-cols-2 lg:grid-cols-4">
          <Select label="Tipo" value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value })}
            options={[{ value: 'PJ', label: 'Pessoa Jurídica' }, { value: 'PF', label: 'Pessoa Física' }]} />
          <Field label="Nome / Razão social" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
          <Field label="Documento" value={form.document} onChange={(e) => setForm({ ...form, document: e.target.value })} required />
          <Field label="E-mail" type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          <div className="sm:col-span-2 lg:col-span-4">
            <button className="rounded-lg bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500">
              Cadastrar
            </button>
          </div>
        </form>
      )}
      <SearchField value={q} onChange={setQ} label="Buscar pessoas" placeholder="Buscar por nome ou documento" />
      {error && <p className="text-sm text-red-400">{error}</p>}
      <DataTable
        headers={['Tipo', 'Nome', 'Documento', 'E-mail', 'Criado em']}
        rows={persons.map((p) => [p.kind, p.name, p.document, p.email ?? '—', new Date(p.createdAt).toLocaleDateString('pt-BR')])}
        empty={debouncedQ ? `Nenhum resultado para '${debouncedQ}'` : 'Nenhum cadastro neste provider.'}
      />
    </div>
  )
}
