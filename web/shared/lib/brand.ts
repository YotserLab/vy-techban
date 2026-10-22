import { api } from './api'

// BrandConfig is the tenant white-label profile resolved from
// whitelabel-service settings. All fields are optional — tenants may
// configure only a subset of the catalog.
export type BrandConfig = {
  name?: string
  logoUrl?: string
  primaryColor?: string
  secondaryColor?: string
  domain?: string
  faviconUrl?: string
  tagline?: string
  footer?: string
  theme?: string
  language?: string
  currency?: string
  timezone?: string
}

// SettingRow mirrors the whitelabel-service Setting payload
// ({settings: [...]} from GET /api/v1/settings, scoped to the JWT
// provider). The shared `Setting` type in api.ts predates ownerKind/
// ownerId, so the full shape is declared here.
type SettingRow = {
  id: string
  ownerKind: string
  ownerId: string
  key: string
  value: string
  version: number
  updatedBy?: string
  updatedAt: string
}

// Maps the whitelabel setting catalog keys onto BrandConfig fields.
const KEY_MAP: Record<string, keyof BrandConfig> = {
  'brand.name': 'name',
  'brand.logo_url': 'logoUrl',
  'brand.primary_color': 'primaryColor',
  'brand.secondary_color': 'secondaryColor',
  'brand.domain': 'domain',
  'brand.favicon_url': 'faviconUrl',
  'whitelabel.tagline': 'tagline',
  'whitelabel.footer': 'footer',
  'whitelabel.theme': 'theme',
  'locale.language': 'language',
  'locale.currency': 'currency',
  'locale.timezone': 'timezone',
}

// Fetches the caller's tenant settings and folds them into a
// BrandConfig. Any failure (missing settings:read scope, service down,
// network error) resolves to an empty config — branding is a
// progressive enhancement and must never block the channel app.
export async function loadBrand(): Promise<BrandConfig> {
  try {
    const res = await api<{ settings: SettingRow[] }>('/api/v1/settings')
    const cfg: BrandConfig = {}
    for (const s of res.settings ?? []) {
      const field = KEY_MAP[s.key]
      if (field && s.value) cfg[field] = s.value
    }
    return cfg
  } catch {
    return {}
  }
}

// Only #rgb and #rrggbb are accepted — the whitelabel catalog stores
// free-form strings, so anything else (rgb(), named colors, injection
// attempts) is ignored.
const HEX_RE = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/

// CSS custom properties overridden on <html>. The acc ramp is derived
// from the tenant primary color via color-mix so hover (acc-300) and
// tint-surface (acc-950) utilities keep a coherent luminance ladder
// instead of collapsing into a single flat hex.
const BRAND_VARS = [
  '--color-acc-300',
  '--color-acc-400',
  '--color-acc-500',
  '--color-acc-950',
  '--color-info-400',
  '--color-info-950',
] as const

type Snapshot = {
  title: string
  faviconHref: string | null
  createdFavicon: HTMLLinkElement | null
  vars: Record<string, string>
}

let snapshot: Snapshot | null = null

function captureSnapshot(): Snapshot {
  const computed = getComputedStyle(document.documentElement)
  const vars: Record<string, string> = {}
  for (const name of BRAND_VARS) vars[name] = computed.getPropertyValue(name)
  const favicon = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  return {
    title: document.title,
    faviconHref: favicon?.getAttribute('href') ?? null,
    createdFavicon: null,
    vars,
  }
}

// Applies the tenant brand at runtime: accent CSS vars (retheming every
// acc-*/info-* utility instantly), document.title keeping the channel
// suffix from the original title ("Marca — Canal"), and the favicon.
// Original values are snapshotted once so resetBrand() can restore
// them; repeated calls re-apply on top of the same snapshot.
export function applyBrand(cfg: BrandConfig) {
  const root = document.documentElement
  if (!snapshot) snapshot = captureSnapshot()

  const primary = cfg.primaryColor && HEX_RE.test(cfg.primaryColor) ? cfg.primaryColor : null
  if (primary) {
    root.style.setProperty('--color-acc-300', `color-mix(in srgb, ${primary} 55%, #ffffff)`)
    root.style.setProperty('--color-acc-400', primary)
    root.style.setProperty('--color-acc-500', `color-mix(in srgb, ${primary} 80%, #000000)`)
    root.style.setProperty('--color-acc-950', `color-mix(in srgb, ${primary} 16%, var(--color-ink-950))`)
  }

  const secondary =
    cfg.secondaryColor && HEX_RE.test(cfg.secondaryColor) ? cfg.secondaryColor : null
  if (secondary) {
    root.style.setProperty('--color-info-400', secondary)
    root.style.setProperty('--color-info-950', `color-mix(in srgb, ${secondary} 16%, var(--color-ink-950))`)
  }

  if (cfg.name) {
    const channel = snapshot.title.split('—')[1]?.trim()
    document.title = channel ? `${cfg.name} — ${channel}` : cfg.name
  }

  if (cfg.faviconUrl && snapshot) {
    let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (!link) {
      link = document.createElement('link')
      link.rel = 'icon'
      document.head.appendChild(link)
      snapshot.createdFavicon = link
    }
    link.href = cfg.faviconUrl
  }
}

// Restores every value captured by the first applyBrand() call: CSS
// vars return to the @theme defaults, the document title is rewritten
// and a created favicon node is removed (or an existing one gets its
// original href back).
export function resetBrand() {
  if (!snapshot) return
  const root = document.documentElement
  for (const name of BRAND_VARS) {
    const original = snapshot.vars[name]
    if (original) {
      root.style.setProperty(name, original)
    } else {
      root.style.removeProperty(name)
    }
  }
  document.title = snapshot.title
  if (snapshot.createdFavicon) {
    snapshot.createdFavicon.remove()
  } else {
    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (link) {
      if (snapshot.faviconHref) {
        link.setAttribute('href', snapshot.faviconHref)
      } else {
        link.removeAttribute('href')
      }
    }
  }
  snapshot = null
}
