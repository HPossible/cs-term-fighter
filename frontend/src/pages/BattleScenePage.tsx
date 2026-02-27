import { useEffect, useReducer, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { ActiveTermPanel } from '../components/battle/ActiveTermPanel'
import { BattleHeader } from '../components/battle/BattleHeader'
import { BattleLogPanel } from '../components/battle/BattleLogPanel'
import { MovePanel } from '../components/battle/MovePanel'
import { TeamPanel } from '../components/battle/TeamPanel'
import { forfeitBattle, getBattle, selectActiveTerm, submitMove } from '../lib/battleApi'
import { battleReducer, initialBattleViewState, resolveBattleSides } from '../lib/battleReducer'
import { connectBattleSocket, type BattleConnectionState } from '../lib/battleSocket'
import type { BattleState } from '../types/battle'
import '../styles/battle.css'

export function BattleScenePage() {
  const { battleId = '' } = useParams()
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const [view, dispatch] = useReducer(battleReducer, initialBattleViewState)
  const [busy, setBusy] = useState(false)
  const [connectionState, setConnectionState] = useState<BattleConnectionState>('connecting')

  const battle = view.battle
  const requestedUserId = searchParams.get('userId') ?? ''
  const currentUserId = requestedUserId || battle?.playerA.playerId || ''
  const worldTarget = currentUserId ? `/world?userId=${encodeURIComponent(currentUserId)}` : '/world'

  useEffect(() => {
    if (!battleId) {
      return
    }
    let cancelled = false

    getBattle(battleId)
      .then((snapshot) => {
        if (!cancelled) {
          dispatch({ type: 'SNAPSHOT_RECEIVED', battle: snapshot })
        }
      })
      .catch((err) => {
        if (!cancelled) {
          dispatch({ type: 'ERROR_SET', message: err instanceof Error ? err.message : 'Failed to load battle' })
        }
      })

    return () => {
      cancelled = true
    }
  }, [battleId])

  useEffect(() => {
    if (!battleId || !currentUserId) {
      return
    }

    return connectBattleSocket({
      battleId,
      userId: currentUserId,
      onSnapshot: (snapshot) => dispatch({ type: 'SNAPSHOT_RECEIVED', battle: snapshot }),
      onError: (message) => dispatch({ type: 'ERROR_SET', message }),
      onConnectionChange: setConnectionState,
    })
  }, [battleId, currentUserId])

  const { me, opponent } = resolveBattleSides(battle, currentUserId)
  const myActiveTerm = me ? me.terms[me.activeTermIndex] : null
  const opponentActiveTerm = opponent ? opponent.terms[opponent.activeTermIndex] : null
  const isMyTurn = battle?.turnPlayerId === me?.playerId && battle?.status === 'ONGOING' && !battle.pendingSwitchFor
  const needsSwitch = battle?.pendingSwitchFor === me?.playerId

  const runAction = async (action: () => Promise<BattleState>) => {
    setBusy(true)
    dispatch({ type: 'ERROR_CLEAR' })
    try {
      const next = await action()
      dispatch({ type: 'SNAPSHOT_RECEIVED', battle: next })
    } catch (err) {
      dispatch({ type: 'ERROR_SET', message: err instanceof Error ? err.message : 'Action failed' })
    } finally {
      setBusy(false)
    }
  }

  if (!battleId) {
    return (
      <main className="battle-layout">
        <section className="battle-card">
          <p className="battle-error">Missing battleId in URL.</p>
          <Link to="/world">Go back to world</Link>
        </section>
      </main>
    )
  }

  const handleReturnToWorld = async () => {
    if (!battle || !me || battle.status === 'COMPLETED') {
      navigate(worldTarget)
      return
    }

    const shouldForfeit = window.confirm(
      'If you want to go back to world, you are going to forfeit. Continue?',
    )
    if (!shouldForfeit) {
      return
    }

    setBusy(true)
    dispatch({ type: 'ERROR_CLEAR' })
    try {
      await forfeitBattle(battle.battleId, me.playerId)
      navigate(worldTarget)
    } catch (err) {
      dispatch({
        type: 'ERROR_SET',
        message: err instanceof Error ? err.message : 'Failed to forfeit battle',
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="battle-layout">
      <section className="battle-card battle-scene">
        <BattleHeader battleId={battleId} battle={battle} connectionState={connectionState} />

        {view.error && <p className="battle-error">{view.error}</p>}
        {!battle && <p className="battle-muted">Loading battle...</p>}

        {battle && (
          <>
            <section className="battle-meta">
              <p>
                Status: <strong>{battle.status}</strong>
                {battle.winnerPlayerId ? (
                  <>
                    {' '}
                    | Winner: <code>{battle.winnerPlayerId}</code>
                  </>
                ) : null}
              </p>
            </section>

            <section className="battle-board">
              <ActiveTermPanel
                label="You"
                side={me}
                activeTerm={myActiveTerm}
                emptyMessage="Set `?userId=` to one of the battle participants."
              />
              <ActiveTermPanel
                label="Opponent"
                side={opponent}
                activeTerm={opponentActiveTerm}
                emptyMessage="Set `?userId=` to one of the battle participants."
              />
            </section>

            {me && myActiveTerm ? (
              <section className="battle-actions">
                <h2>Actions</h2>
                {needsSwitch ? <p className="battle-warning">Your active term fainted. Select a replacement.</p> : null}

                <MovePanel
                  moves={myActiveTerm.moves}
                  disabled={!isMyTurn || busy}
                  onSelectMove={(moveId) => runAction(() => submitMove(battle.battleId, me.playerId, moveId))}
                />

                {needsSwitch ? (
                  <TeamPanel
                    terms={me.terms}
                    activeTermId={myActiveTerm.ownedTermId}
                    disabled={busy}
                    onSelectTerm={(termId) => runAction(() => selectActiveTerm(battle.battleId, me.playerId, termId))}
                  />
                ) : null}

                <button
                  className="battle-forfeit"
                  type="button"
                  disabled={busy || battle.status === 'COMPLETED'}
                  onClick={() => runAction(() => forfeitBattle(battle.battleId, me.playerId))}
                >
                  Forfeit
                </button>
              </section>
            ) : null}

            <BattleLogPanel events={battle.events} />
          </>
        )}

        <footer className="battle-footer-links">
          <button className="battle-nav-button" type="button" disabled={busy} onClick={handleReturnToWorld}>
            Back to world
          </button>
          {battle && battle.playerA.playerId !== currentUserId ? (
            <Link to={`/battle/${battle.battleId}?userId=${encodeURIComponent(battle.playerA.playerId)}`}>View as Player A</Link>
          ) : null}
          {battle && battle.playerB.playerId !== currentUserId ? (
            <Link to={`/battle/${battle.battleId}?userId=${encodeURIComponent(battle.playerB.playerId)}`}>View as Player B</Link>
          ) : null}
        </footer>
      </section>
    </main>
  )
}
