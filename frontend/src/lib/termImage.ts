import chatgptIcon from '../assets/terms/chatgpt.png'
import claudeIcon from '../assets/terms/claude.png'
import cppIcon from '../assets/terms/c++.png'
import dockerIcon from '../assets/terms/docker.png'
import geminiIcon from '../assets/terms/gemini.png'
import gitIcon from '../assets/terms/git.png'
import javaIcon from '../assets/terms/java.png'
import pythonIcon from '../assets/terms/python.png'
import reactIcon from '../assets/terms/react.png'
import recursionIcon from '../assets/terms/recursion.png'

const TERM_IMAGE_BY_KEY: Record<string, string> = {
  chatgpt: chatgptIcon,
  claude: claudeIcon,
  cpp: cppIcon,
  docker: dockerIcon,
  gemini: geminiIcon,
  git: gitIcon,
  java: javaIcon,
  python: pythonIcon,
  react: reactIcon,
  recursion: recursionIcon,
}

const TERM_KEY_ALIASES: Record<string, string> = {
  'c++': 'cpp',
  'c-plus-plus': 'cpp',
  cplusplus: 'cpp',
  golang: 'claude',
  go: 'claude',
  redis: 'recursion',
}

const INLINE_PLACEHOLDER_IMAGE =
  'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 96 96"><rect width="96" height="96" rx="14" fill="%231F2937"/><rect x="10" y="10" width="76" height="76" rx="10" fill="%23374151"/><text x="48" y="56" text-anchor="middle" fill="%239CA3AF" font-size="16" font-family="Arial">TERM</text></svg>'

function normalizeTermKey(raw: string | undefined): string {
  const trimmed = (raw ?? '').trim().toLowerCase()
  if (!trimmed) return ''
  const basic = trimmed.replace(/_/g, '-').replace(/\s+/g, '-')
  return TERM_KEY_ALIASES[basic] ?? basic
}

function imageFromTermKey(raw: string | undefined): string | undefined {
  const normalized = normalizeTermKey(raw)
  if (!normalized) return undefined
  return TERM_IMAGE_BY_KEY[normalized]
}

function inferTermKeyFromImagePath(rawImageUrl: string): string {
  const noQuery = rawImageUrl.split('#')[0]?.split('?')[0] ?? rawImageUrl
  const file = noQuery.split('/').pop() ?? ''
  const withoutExt = file.replace(/\.[^.]+$/, '')
  return normalizeTermKey(withoutExt)
}

function isExternalURL(value: string): boolean {
  return value.startsWith('http://') || value.startsWith('https://') || value.startsWith('data:') || value.startsWith('blob:')
}

export function fallbackTermImageUrl(): string {
  return INLINE_PLACEHOLDER_IMAGE
}

export function resolveTermImageUrl(rawImageUrl: string | undefined, termKey?: string, fallbackName?: string): string {
  const trimmed = rawImageUrl?.trim() ?? ''
  if (isExternalURL(trimmed)) {
    return trimmed
  }

  const inferredFromPath = imageFromTermKey(inferTermKeyFromImagePath(trimmed))
  if (inferredFromPath) {
    return inferredFromPath
  }

  const localFromTermKey = imageFromTermKey(termKey)
  if (localFromTermKey) {
    return localFromTermKey
  }

  const localFromName = imageFromTermKey(fallbackName)
  if (localFromName) {
    return localFromName
  }

  if (trimmed.length > 0) {
    return trimmed
  }
  return fallbackTermImageUrl()
}
