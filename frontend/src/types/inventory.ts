export type TermRarity = 'COMMON' | 'RARE' | 'LEGENDARY'

// Mirrors fields from term_definitions + owned_terms in backend/db/init/001_init.sql.
export type OwnedTermInventoryEntry = {
  id: string // owned_terms.id
  userId: string // owned_terms.user_id
  termDefinitionId: string // owned_terms.term_definition_id
  termKey: string // term_definitions.term_key
  name: string // term_definitions.name
  rarity: TermRarity // term_definitions.rarity
  nickname?: string // owned_terms.nickname
  level: number // owned_terms.level
  xp: number // owned_terms.xp
  currentHp: number // owned_terms.current_hp
  maxHp: number // owned_terms.max_hp
  power: number // owned_terms.power
  moves: string[] // term_definitions.moves
  iconPath: string
}
