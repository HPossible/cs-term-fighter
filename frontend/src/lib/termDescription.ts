const TERM_DESCRIPTION_BY_KEY: Record<string, string> = {
  react: 'A focused attacker that rewards repeated cast of certain util',
  python: 'A poisonous attacker that deals growing damage over time',
  cpp: 'A combo-based attacker that unlocks huge burst through chains',
  java: 'A scaling attacker that heavily buffs its next attack',
  chatgpt: 'A glass-cannon attacker that can unleash extreme burst damage',
  claude: 'A routine-based attacker that builds stacks before bursting',
  docker: 'An agressive defender that grants decent damage',
  git: 'A tactical defender that rewinds damage and rollback states',
  recursion: 'A stall-focused defender that survives through massive healing',
  gemini: 'A tanky defender that sustains through drain and recovery',
}

function normalizeTermKey(rawValue: string | undefined): string {
  const value = (rawValue ?? '').trim().toLowerCase()
  if (!value) return ''
  switch (value) {
    case 'c++':
    case 'c-plus-plus':
    case 'cplusplus':
      return 'cpp'
    case 'redis':
      return 'recursion'
    case 'golang':
    case 'go':
      return 'claude'
    default:
      return value
  }
}

export function termDescription(rawValue: string | undefined): string {
  const key = normalizeTermKey(rawValue)
  return TERM_DESCRIPTION_BY_KEY[key] ?? 'No description available.'
}
