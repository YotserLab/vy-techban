import { useId } from 'react'
import { Search } from 'lucide-react'

export function SearchField({ value, onChange, label, placeholder }: {
  value: string
  onChange: (value: string) => void
  label: string
  placeholder?: string
}) {
  const inputId = useId()
  return (
    <div className="relative w-full max-w-md">
      <label htmlFor={inputId} className="sr-only">{label}</label>
      <Search size={15} strokeWidth={1.75} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-fg-600" />
      <input id={inputId} type="search" value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder ?? label}
        className="w-full rounded-lg border border-ink-600 bg-ink-950 py-2 pl-9 pr-3 text-sm text-fg-100 placeholder:text-fg-600 outline-none transition-colors focus:border-acc-400/70" />
    </div>
  )
}
