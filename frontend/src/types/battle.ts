export type BattleStatus = 'ONGOING' | 'COMPLETED'
export type BattleActionMode = 'COMMAND' | 'FIGHT' | 'SWITCH'

export type BattleMove = {
  moveId: string
  name: string
  power: number
  accuracy: number
  remaining: number
}

export type BattleTermState = {
  ownedTermId: string
  name: string
  nickname?: string
  termKey?: string
  rarity?: string
  imageUrl?: string
  level: number
  xp: number
  hp: number
  maxHp: number
  power: number
  fainted: boolean
  moves: BattleMove[]
}

export type BattleSideState = {
  playerId: string
  username: string
  startingElo: number
  currentElo: number
  terms: BattleTermState[]
  activeTermIndex: number
}

export type BattleEvent = {
  type: string
  message: string
  actorPlayerId?: string
  turn: number
  occurredAt: string
}

export type BattleState = {
  battleId: string
  status: BattleStatus
  turn: number
  turnPlayerId: string
  playerA: BattleSideState
  playerB: BattleSideState
  pendingSwitchFor?: string
  winnerPlayerId?: string
  events: BattleEvent[]
  createdAt: string
  updatedAt: string
  version: number
}

export type CreateBattleResponse = {
  battleId: string
  status: BattleStatus
  entryType: 'PVP' | 'WILD'
}
