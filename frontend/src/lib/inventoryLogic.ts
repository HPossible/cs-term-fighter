import type { OwnedTermInventoryEntry } from '../types/inventory.js'

const MAX_TERM_LEVEL = 5
const MAX_TERM_XP = 300

export function rarityClass(rarity: OwnedTermInventoryEntry['rarity']): string {
  if (rarity === 'LEGENDARY') return 'term-rarity-legendary'
  if (rarity === 'RARE') return 'term-rarity-rare'
  return 'term-rarity-common'
}

export function xpThresholdForLevel(level: number): number {
  if (level <= 1) return 0
  if (level === 2) return 10
  if (level === 3) return 50
  if (level === 4) return 140
  return MAX_TERM_XP
}

function clampXP(xp: number): number {
  return Math.max(0, Math.min(xp, MAX_TERM_XP))
}

export function xpProgress(level: number, xp: number): { percent: number; xpLabel: string; toNextLabel: string } {
  const normalizedLevel = Math.max(1, Math.min(level, MAX_TERM_LEVEL))
  const normalizedXP = clampXP(xp)
  if (normalizedLevel >= MAX_TERM_LEVEL) {
    return {
      percent: 100,
      xpLabel: `XP ${normalizedXP}/${MAX_TERM_XP}`,
      toNextLabel: 'XP to next: 0 (MAX)',
    }
  }

  const levelStartXP = xpThresholdForLevel(normalizedLevel)
  const nextLevelStartXP = xpThresholdForLevel(normalizedLevel + 1)
  const span = Math.max(1, nextLevelStartXP - levelStartXP)
  const extraXP = Math.max(0, Math.min(normalizedXP - levelStartXP, span))
  const remainingToNext = Math.max(0, nextLevelStartXP - normalizedXP)
  const percent = (extraXP / span) * 100

  return {
    percent,
    xpLabel: `XP ${normalizedXP}/${MAX_TERM_XP}`,
    toNextLabel: `XP to next: ${remainingToNext}`,
  }
}
