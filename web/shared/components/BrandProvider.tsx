import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { applyBrand, loadBrand, resetBrand, type BrandConfig } from '@shared/lib/brand'

// BrandContext carries the resolved tenant BrandConfig to the chrome
// (AppShell reads logo/name/tagline from it). Defaults to an empty
// config so consumers outside a provider degrade to platform branding.
const BrandContext = createContext<BrandConfig>({})

// BrandProvider loads the tenant white-label settings once on mount,
// applies them to the document (CSS vars, title, favicon) and exposes
// the config via useBrand(). Unmounting restores the platform theme.
export function BrandProvider({ children }: { children: ReactNode }) {
  const [brand, setBrand] = useState<BrandConfig>({})

  useEffect(() => {
    let cancelled = false
    loadBrand().then((cfg) => {
      if (cancelled) return
      applyBrand(cfg)
      setBrand(cfg)
    })
    return () => {
      cancelled = true
      resetBrand()
    }
  }, [])

  return <BrandContext.Provider value={brand}>{children}</BrandContext.Provider>
}

// The hook is intentionally co-located with the provider — both halves
// of the contract live in one file.
// eslint-disable-next-line react-refresh/only-export-components
export function useBrand(): BrandConfig {
  return useContext(BrandContext)
}
