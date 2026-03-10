import type { BattleSideState, BattleState } from '../types/battle.js'

export type BattleViewState = {
  battle: BattleState | null
  error: string | null
}

export type BattleViewAction =
  | { type: 'SNAPSHOT_RECEIVED'; battle: BattleState }
  | { type: 'ERROR_SET'; message: string }
  | { type: 'ERROR_CLEAR' }

export const initialBattleViewState: BattleViewState = {
  battle: null,
  error: null,
}

export function battleReducer(state: BattleViewState, action: BattleViewAction): BattleViewState {
  switch (action.type) {
    case 'SNAPSHOT_RECEIVED': {
      const current = state.battle
      if (
        current &&
        current.battleId === action.battle.battleId &&
        action.battle.version <= current.version
      ) {
        return state
      }
      return {
        battle: action.battle,
        error: null,
      }
    }
    case 'ERROR_SET':
      return {
        ...state,
        error: action.message,
      }
    case 'ERROR_CLEAR':
      return {
        ...state,
        error: null,
      }
    default:
      return state
  }
}

export function resolveBattleSides(battle: BattleState | null, currentUserId: string): {
  me: BattleSideState | null
  opponent: BattleSideState | null
} {
  if (!battle) {
    return { me: null, opponent: null }
  }
  if (battle.playerA.playerId === currentUserId) {
    return { me: battle.playerA, opponent: battle.playerB }
  }
  if (battle.playerB.playerId === currentUserId) {
    return { me: battle.playerB, opponent: battle.playerA }
  }
  return { me: null, opponent: null }
}
