import { useId } from 'react'

export function SearchField({ value, onChange, label, placeholder }: {
  value: string
  onChange: (value: string) => void
  label: string
  placeholder?: string
}) {
  const inputId = useId()
  return (
    <div>
      <label htmlFor={inputId} className="sr-only">{label}</label>
      <input id={inputId} type="search" value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder ?? label}
        className="w-full max-w-md rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-emerald-600" />
    </div>
  )
}
