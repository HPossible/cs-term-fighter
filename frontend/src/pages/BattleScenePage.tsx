import { useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import battleMusic from '../assets/battlemusic.mp3'
import { BattleCommandPanel } from '../components/battle/BattleCommandPanel'
import { BattleLogPanel } from '../components/battle/BattleLogPanel'
import { BattleMoveGrid } from '../components/battle/BattleMoveGrid'
import { BattleNotificationTicker } from '../components/battle/BattleNotificationTicker'
import { BattleSceneStage } from '../components/battle/BattleSceneStage'
import { BattleSwitchPanel } from '../components/battle/BattleSwitchPanel'
import { useAnimatedBattleHP } from '../lib/animatedBattleHp'
import { useAudioSettings } from '../lib/audioSettingsHooks'
import { useAuth } from '../lib/authHooks'
import {
  collectEventNotifications,
  createJoinNotification,
  createLocalMoveNotification,
  postTypingHoldMs,
  syncNotificationCursor,
  typingDurationMs,
  type BattleNotification,
  type BattleNotificationCursor,
} from '../lib/battleNotification'
import { forfeitBattle, getBattle, selectActiveTerm, submitMove } from '../lib/battleApi'
import { readTransitionToken, usePageTransition } from '../lib/pageTransitionHooks'
import { battleReducer, initialBattleViewState, resolveBattleSides } from '../lib/battleReducer'
import { connectBattleSocket } from '../lib/battleSocket'
import type { BattleActionMode, BattleState } from '../types/battle'
import '../styles/battle.css'

export function BattleScenePage() {
  const location = useLocation()
  const { battleId = '' } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const { beginCover, markRouteReady, abortTransition, isTransitioning } = usePageTransition()
  const { muted: audioMuted, volume: audioVolume, setMuted: setAudioMuted, setVolume: setAudioVolume } = useAudioSettings()
  const [view, dispatch] = useReducer(battleReducer, initialBattleViewState)
  const [busy, setBusy] = useState(false)
  const [actionMode, setActionMode] = useState<BattleActionMode>('COMMAND')
  const [isLogOpen, setIsLogOpen] = useState(false)
  const [battleSocketConnected, setBattleSocketConnected] = useState(false)
  const [notificationQueue, setNotificationQueue] = useState<BattleNotification[]>([])
  const [activeNotification, setActiveNotification] = useState<BattleNotification | null>(null)
  const [typedChars, setTypedChars] = useState(0)
  const [notificationLocked, setNotificationLocked] = useState(false)
  const transitionToken = useMemo(() => readTransitionToken(location.state), [location.state])

  const notificationCursorRef = useRef<BattleNotificationCursor | null>(null)
  const localMoveSuppressionsRef = useRef<string[]>([])
  const localNotificationSeqRef = useRef(1)
  const battleMusicRef = useRef<HTMLAudioElement | null>(null)

  const battle = view.battle
  const animatedBattle = useAnimatedBattleHP(battle)
  const currentUserId = user?.userId ?? ''
  const worldTarget = '/world'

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
      setBattleSocketConnected(false)
      return
    }

    setBattleSocketConnected(false)
    return connectBattleSocket({
      battleId,
      onSnapshot: (snapshot) => dispatch({ type: 'SNAPSHOT_RECEIVED', battle: snapshot }),
      onError: (message) => dispatch({ type: 'ERROR_SET', message }),
      onConnectionChange: (state) => {
        setBattleSocketConnected(state === 'connected')
      },
    })
  }, [battleId, currentUserId])

  useEffect(() => {
    if (!transitionToken || !battle || !battleSocketConnected) {
      return
    }
    markRouteReady(transitionToken)
  }, [battle, battleSocketConnected, markRouteReady, transitionToken])

  useEffect(() => {
    notificationCursorRef.current = null
    localMoveSuppressionsRef.current = []
    localNotificationSeqRef.current = 1
    setNotificationQueue([])
    setActiveNotification(null)
    setTypedChars(0)
    setNotificationLocked(false)
  }, [battleId])

  useEffect(() => {
    if (!battle || !currentUserId) {
      return
    }

    let cursor = syncNotificationCursor(notificationCursorRef.current, battle)
    const joined = createJoinNotification(cursor)
    cursor = joined.cursor

    const delta = collectEventNotifications({
      battle,
      currentUserId,
      cursor,
      suppressSelfMoveNames: localMoveSuppressionsRef.current,
    })

    notificationCursorRef.current = delta.cursor
    localMoveSuppressionsRef.current = delta.remainingSuppressedSelfMoveNames

    const next: BattleNotification[] = []
    if (joined.notification) {
      next.push(joined.notification)
    }
    next.push(...delta.notifications)

    if (next.length > 0) {
      setNotificationQueue((current) => [...current, ...next])
    }
  }, [battle, currentUserId])

  useEffect(() => {
    if (activeNotification || notificationQueue.length === 0) {
      return
    }

    const [next] = notificationQueue
    setNotificationQueue((current) => {
      if (current.length === 0) {
        return current
      }
      return current.slice(1)
    })
    setActiveNotification(next)
    setTypedChars(0)
  }, [activeNotification, notificationQueue])

  useEffect(() => {
    if (!activeNotification) {
      return
    }

    if (activeNotification.blocking) {
      setNotificationLocked(true)
    }

    const fullLength = activeNotification.text.length
    if (fullLength <= 0) {
      setTypedChars(0)
      return
    }

    let chars = 0
    const stepMs = Math.max(18, Math.floor(typingDurationMs(activeNotification.text) / fullLength))
    const timerId = window.setInterval(() => {
      chars += 1
      setTypedChars(Math.min(chars, fullLength))
      if (chars >= fullLength) {
        window.clearInterval(timerId)
      }
    }, stepMs)

    return () => {
      window.clearInterval(timerId)
    }
  }, [activeNotification])

  useEffect(() => {
    if (!activeNotification) {
      return
    }

    if (typedChars < activeNotification.text.length) {
      return
    }

    const holdMs = postTypingHoldMs(activeNotification.text, activeNotification.blocking)
    const timerId = window.setTimeout(() => {
      if (activeNotification.blocking) {
        setNotificationLocked(false)
      }
      setActiveNotification(null)
      setTypedChars(0)
    }, holdMs)

    return () => {
      window.clearTimeout(timerId)
    }
  }, [activeNotification, typedChars])

  useEffect(() => {
    const music = new Audio(battleMusic)
    music.loop = true
    music.preload = 'auto'
    battleMusicRef.current = music

    const startPlayback = () => {
      void music.play().catch(() => {})
    }

    startPlayback()
    window.addEventListener('pointerdown', startPlayback, { once: true })
    window.addEventListener('keydown', startPlayback, { once: true })

    return () => {
      window.removeEventListener('pointerdown', startPlayback)
      window.removeEventListener('keydown', startPlayback)
      music.pause()
      battleMusicRef.current = null
    }
  }, [])

  useEffect(() => {
    const music = battleMusicRef.current
    if (!music) {
      return
    }

    music.muted = audioMuted
    music.volume = Math.max(0, Math.min(audioVolume, 1))
    if (!audioMuted) {
      void music.play().catch(() => {})
    }
  }, [audioMuted, audioVolume])

  const { me, opponent } = resolveBattleSides(animatedBattle, currentUserId)
  const { me: rawMe } = resolveBattleSides(battle, currentUserId)
  const myActiveTerm = me ? me.terms[me.activeTermIndex] : null
  const rawMyActiveTerm = rawMe ? rawMe.terms[rawMe.activeTermIndex] : null
  const opponentActiveTerm = opponent ? opponent.terms[opponent.activeTermIndex] : null
  const hasAuthoritativeSide = Boolean(rawMe)
  const isMyTurn = battle?.turnPlayerId === rawMe?.playerId && battle?.status === 'ONGOING' && !battle.pendingSwitchFor
  const needsSwitch = battle?.pendingSwitchFor === rawMe?.playerId
  const disabledSwitchTermIDs = useMemo(() => {
    const ids = new Set<string>()
    if (!rawMe) {
      return ids
    }
    rawMe.terms.forEach((term) => {
      if (term.fainted || term.hp <= 0) {
        ids.add(term.ownedTermId)
      }
    })
    return ids
  }, [rawMe])

  useEffect(() => {
    if (!battle || !rawMe) {
      setActionMode('COMMAND')
      return
    }
    if (battle.status === 'COMPLETED') {
      setActionMode('COMMAND')
      return
    }
    if (battle.pendingSwitchFor === rawMe.playerId) {
      setActionMode('SWITCH')
      return
    }
    setActionMode((current) => (current === 'SWITCH' ? 'COMMAND' : current))
  }, [battle, rawMe])

  const runAction = async (action: () => Promise<BattleState>) => {
    setBusy(true)
    dispatch({ type: 'ERROR_CLEAR' })
    try {
      const next = await action()
      dispatch({ type: 'SNAPSHOT_RECEIVED', battle: next })
      if (rawMe && next.pendingSwitchFor === rawMe.playerId) {
        setActionMode('SWITCH')
      } else {
        setActionMode('COMMAND')
      }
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

  const transitionBackToWorld = async (forfeitFirst: boolean) => {
    if (isTransitioning) {
      return
    }
    setBusy(true)
    dispatch({ type: 'ERROR_CLEAR' })

    let token: string | null = null
    try {
      token = await beginCover('Returning to world...')
      if (forfeitFirst && battle && rawMe && battle.status !== 'COMPLETED') {
        await forfeitBattle(battle.battleId)
      }
      navigate(worldTarget, { state: { transitionToken: token } })
    } catch (err) {
      if (token) {
        abortTransition(token)
      }
      dispatch({
        type: 'ERROR_SET',
        message: err instanceof Error ? err.message : 'Failed to return to world',
      })
    } finally {
      setBusy(false)
    }
  }

  const handleForfeitToWorld = async () => {
    if (!battle || !rawMe || battle.status === 'COMPLETED') {
      await transitionBackToWorld(false)
      return
    }

    await transitionBackToWorld(true)
  }

  const interactionBusy = busy || notificationLocked
  const typingText = activeNotification ? activeNotification.text.slice(0, typedChars) : ''
  const isTyping = Boolean(activeNotification) && typedChars < (activeNotification?.text.length ?? 0)

  return (
    <main className="battle-layout">
      <section className="battle-scene">
        <BattleNotificationTicker visible={Boolean(activeNotification)} typedText={typingText} isTyping={isTyping} />

        <section className="battle-audio-controls" aria-label="Battle audio controls">
          <button type="button" onClick={() => setAudioMuted((value) => !value)}>
            {audioMuted ? 'Unmute Music' : 'Mute Music'}
          </button>
          <label>
            Volume
            <input
              type="range"
              min={0}
              max={100}
              value={Math.round(audioVolume * 100)}
              onChange={(event) => setAudioVolume(Number(event.target.value) / 100)}
            />
          </label>
        </section>

        {view.error && <p className="battle-error">{view.error}</p>}
        {!battle && <p className="battle-muted">Loading battle...</p>}

        {battle && (
          <>
            {!rawMe || !opponent ? <p className="battle-warning">You are not a participant in this battle.</p> : null}

            <section className="battle-stage-shell">
              <BattleSceneStage
                me={me}
                opponent={opponent}
                myActiveTerm={myActiveTerm}
                opponentActiveTerm={opponentActiveTerm}
              />

              {me && myActiveTerm ? (
                <section className="battle-actions-shell battle-overlay-panel">
                  {actionMode === 'COMMAND' ? (
                    <BattleCommandPanel
                      mode={actionMode}
                      busy={interactionBusy}
                      isMyTurn={isMyTurn}
                      needsSwitch={Boolean(needsSwitch)}
                      isCompleted={battle.status === 'COMPLETED'}
                      hasActiveTerm={Boolean(myActiveTerm)}
                      logOpen={isLogOpen}
                      onOpenFight={() => setActionMode('FIGHT')}
                      onOpenSwitch={() => setActionMode('SWITCH')}
                      onForfeit={handleForfeitToWorld}
                      onToggleLog={() => setIsLogOpen((current) => !current)}
                    />
                  ) : null}

                  {actionMode === 'FIGHT' && !needsSwitch ? (
                    <BattleMoveGrid
                      moves={myActiveTerm.moves}
                      disabled={!hasAuthoritativeSide || !isMyTurn || interactionBusy || battle.status === 'COMPLETED'}
                      onSelectMove={(moveId) => {
                        if (!rawMe) return
                        const move = myActiveTerm.moves.find((entry) => entry.moveId === moveId)
                        const moveName = move?.name ?? 'an ability'
                        const seq = localNotificationSeqRef.current
                        localNotificationSeqRef.current += 1
                        setNotificationQueue((current) => [
                          ...current,
                          createLocalMoveNotification(moveName, `${battle.battleId}:${seq}`),
                        ])
                        localMoveSuppressionsRef.current.push(moveName)
                        void runAction(() => submitMove(battle.battleId, moveId))
                      }}
                      onBack={() => setActionMode('COMMAND')}
                    />
                  ) : null}

                  {actionMode === 'SWITCH' ? (
                    <BattleSwitchPanel
                      terms={me.terms}
                      activeTermId={rawMyActiveTerm?.ownedTermId ?? myActiveTerm.ownedTermId}
                      disabled={
                        !hasAuthoritativeSide || interactionBusy || battle.status === 'COMPLETED' || (!needsSwitch && !isMyTurn)
                      }
                      disabledTermIDs={disabledSwitchTermIDs}
                      forceMode={Boolean(needsSwitch)}
                      onSelectTerm={(termId) => {
                        if (!rawMe) return
                        void runAction(() => selectActiveTerm(battle.battleId, termId))
                      }}
                      onBack={() => setActionMode('COMMAND')}
                    />
                  ) : null}
                </section>
              ) : null}
            </section>

            <BattleLogPanel events={battle.events} open={isLogOpen} onToggle={() => setIsLogOpen((current) => !current)} />
          </>
        )}
      </section>
    </main>
  )
}
