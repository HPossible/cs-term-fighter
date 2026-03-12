export type BattleStatus = 'ONGOING' | 'COMPLETED'
export type BattleActionMode = 'COMMAND' | 'FIGHT' | 'SWITCH'

export type BattleMove = {
  moveId: string
  name: string
  slot?: number
  power: number
  accuracy: number
  remaining: number
  effects?: BattleMoveEffect[]
}

export type BattleMoveEffect = {
  type: string
  amount?: number
  duration?: number
  requiredPrevSlot?: number
  bonusDamage?: number
  bonusPerStack?: number
  maxStacks?: number
  multiplier?: number
  maxMultiplier?: number
  uniqueStatusKey?: string
  sequence?: number[]
}

export type BattlePoisonState = {
  sequence?: number[]
  index?: number
  sourceKey?: string
}

export type BattleTermVolatileState = {
  lastSuccessfulMoveSlot?: number
  lastMoveHit?: boolean
  nextDamageMultiplier?: number
  routineStacks?: number
  previousTurnStartHp?: number
  poisons?: BattlePoisonState[]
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
  volatile?: BattleTermVolatileState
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
