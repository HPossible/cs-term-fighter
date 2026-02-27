import { getBattleWsUrl } from './battleApi.js'
import type { BattleState } from '../types/battle.js'

export type BattleConnectionState = 'connecting' | 'connected' | 'disconnected'

type BattleSocketParams = {
  battleId: string
  userId: string
  onSnapshot: (battle: BattleState) => void
  onError: (message: string) => void
  onConnectionChange: (state: BattleConnectionState) => void
}

export function connectBattleSocket(params: BattleSocketParams): () => void {
  const { battleId, userId, onSnapshot, onError, onConnectionChange } = params
  const socket = new WebSocket(getBattleWsUrl(battleId, userId))

  onConnectionChange('connecting')

  socket.onopen = () => {
    onConnectionChange('connected')
  }

  socket.onmessage = (event) => {
    try {
      const envelope = JSON.parse(event.data) as { type?: string; data?: unknown; error?: string }
      if (envelope.type === 'battle_snapshot' && envelope.data) {
        onSnapshot(envelope.data as BattleState)
      } else if (envelope.type === 'error') {
        onError(envelope.error ?? 'WebSocket error')
      }
    } catch {
      onError('Failed to parse WebSocket message')
    }
  }

  socket.onerror = () => onConnectionChange('disconnected')
  socket.onclose = () => onConnectionChange('disconnected')

  const pingInterval = window.setInterval(() => {
    if (socket.readyState === WebSocket.OPEN) {
      socket.send(JSON.stringify({ type: 'ping' }))
    }
  }, 20000)

  return () => {
    window.clearInterval(pingInterval)
    socket.close()
  }
}
