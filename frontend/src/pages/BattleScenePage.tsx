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
  createLocalSwitchNotification,
  postTypingHoldMs,
  syncNotificationCursor,
  typingDurationMs,
  type BattleNotification,
  type BattleNotificationCursor,
} from '../lib/battleNotification'
import {
  enqueueBattlePresentation,
  releaseReadyBattlePresentations,
  type PendingBattlePresentation,
} from '../lib/battlePresentationQueue'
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
  const { muted: audioMuted, volume: audioVolume } = useAudioSettings()
  const [view, dispatch] = useReducer(battleReducer, initialBattleViewState)
  const [busy, setBusy] = useState(false)
  const [actionMode, setActionMode] = useState<BattleActionMode>('COMMAND')
  const [isLogOpen, setIsLogOpen] = useState(false)
  const [battleSocketConnected, setBattleSocketConnected] = useState(false)
  const [presentedBattle, setPresentedBattle] = useState<BattleState | null>(null)
  const [notificationQueue, setNotificationQueue] = useState<BattleNotification[]>([])
  const [typedChars, setTypedChars] = useState(0)
  const transitionToken = useMemo(() => readTransitionToken(location.state), [location.state])

  const notificationCursorRef = useRef<BattleNotificationCursor | null>(null)
  const localMoveSuppressionsRef = useRef<string[]>([])
  const localSwitchSuppressionsRef = useRef<string[]>([])
  const pendingLocalActionNotificationIdsRef = useRef<string[]>([])
  const localNotificationSeqRef = useRef(1)
  const pendingPresentationsRef = useRef<PendingBattlePresentation[]>([])
  const pendingActionModeRef = useRef<BattleActionMode | null>(null)
  const notificationInProgressRef = useRef(false)
  const battleMusicRef = useRef<HTMLAudioElement | null>(null)

  const scopedAuthoritativeBattle = view.battle?.battleId === battleId ? view.battle : null
  const activeNotification = notificationQueue[0] ?? null
  const notificationInProgress = notificationQueue.length > 0
  const animatedBattle = useAnimatedBattleHP(presentedBattle)
  const currentUserId = user?.userId ?? ''
  const worldTarget = '/world'

  const queueLocalActionNotification = (item: BattleNotification) => {
    notificationInProgressRef.current = true
    setNotificationQueue((current) => [...current, item])
    pendingLocalActionNotificationIdsRef.current.push(item.id)
  }

  const consumePendingLocalActionNotification = (notificationId: string) => {
    const queue = pendingLocalActionNotificationIdsRef.current
    const index = queue.indexOf(notificationId)
    if (index < 0) {
      return
    }
    queue.splice(index, 1)
  }

  const consumePendingLocalActionsForSnapshot = (count: number): string | null => {
    const target = Math.max(0, Math.floor(count))
    let firstConsumedID: string | null = null
    for (let i = 0; i < target; i += 1) {
      const localId = pendingLocalActionNotificationIdsRef.current.shift()
      if (!firstConsumedID && localId) {
        firstConsumedID = localId
      }
    }
    return firstConsumedID
  }

  const releasePendingPresentations = (completedNotificationId: string | null = null) => {
    const released = releaseReadyBattlePresentations({
      queue: pendingPresentationsRef.current,
      completedNotificationId,
    })
    pendingPresentationsRef.current = released.queue

    if (released.released.length === 0) {
      return
    }

    const next = released.released[released.released.length - 1]
    setPresentedBattle((current) => {
      if (current?.battleId === next.battleId && current.version === next.version) {
        return current
      }
      return next
    })
  }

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
    if (!transitionToken) {
      return
    }
    if (!scopedAuthoritativeBattle && !view.error) {
      return
    }
    markRouteReady(transitionToken)
  }, [markRouteReady, scopedAuthoritativeBattle, transitionToken, view.error])

  useEffect(() => {
    notificationCursorRef.current = null
    localMoveSuppressionsRef.current = []
    localSwitchSuppressionsRef.current = []
    pendingLocalActionNotificationIdsRef.current = []
    localNotificationSeqRef.current = 1
    pendingPresentationsRef.current = []
    pendingActionModeRef.current = null
    setNotificationQueue([])
    setTypedChars(0)
    setPresentedBattle(null)
  }, [battleId])

  useEffect(() => {
    notificationInProgressRef.current = notificationInProgress
  }, [notificationInProgress])

  useEffect(() => {
    if (!scopedAuthoritativeBattle || !currentUserId) {
      return
    }

    let cursor = syncNotificationCursor(notificationCursorRef.current, scopedAuthoritativeBattle)
    const joined = createJoinNotification(cursor)
    cursor = joined.cursor

    const delta = collectEventNotifications({
      battle: scopedAuthoritativeBattle,
      currentUserId,
      cursor,
      suppressSelfMoveNames: localMoveSuppressionsRef.current,
      suppressSelfSwitchTermNames: localSwitchSuppressionsRef.current,
    })

    notificationCursorRef.current = delta.cursor
    localMoveSuppressionsRef.current = delta.remainingSuppressedSelfMoveNames
    localSwitchSuppressionsRef.current = delta.remainingSuppressedSelfSwitchTermNames

    const next: BattleNotification[] = []
    if (joined.notification) {
      next.push(joined.notification)
    }
    next.push(...delta.notifications)

    if (next.length > 0) {
      setNotificationQueue((current) => [...current, ...next])
    }

    const consumedLocalNotificationId = consumePendingLocalActionsForSnapshot(delta.consumedSuppressedSelfActionCount)
    const releaseOnNotificationId = consumedLocalNotificationId ?? delta.actionNotificationId

    pendingPresentationsRef.current = enqueueBattlePresentation(pendingPresentationsRef.current, {
      battle: scopedAuthoritativeBattle,
      releaseOnNotificationId,
    })

    releasePendingPresentations()
  }, [scopedAuthoritativeBattle, currentUserId])

  useEffect(() => {
    if (scopedAuthoritativeBattle) {
      return
    }
    pendingPresentationsRef.current = []
    setPresentedBattle(null)
  }, [scopedAuthoritativeBattle])

  useEffect(() => {
    setTypedChars(0)
  }, [activeNotification?.id])

  useEffect(() => {
    if (!activeNotification) {
      return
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
      const completedNotificationId = activeNotification.id
      consumePendingLocalActionNotification(completedNotificationId)
      setNotificationQueue((current) => {
        if (current.length === 0) {
          return current
        }
        return current.slice(1)
      })
      releasePendingPresentations(completedNotificationId)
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
  const { me: rawMe } = resolveBattleSides(scopedAuthoritativeBattle, currentUserId)
  const myActiveTerm = me ? me.terms[me.activeTermIndex] : null
  const rawMyActiveTerm = rawMe ? rawMe.terms[rawMe.activeTermIndex] : null
  const opponentActiveTerm = opponent ? opponent.terms[opponent.activeTermIndex] : null
  const hasAuthoritativeSide = Boolean(rawMe)
  const isMyTurn =
    scopedAuthoritativeBattle?.turnPlayerId === rawMe?.playerId &&
    scopedAuthoritativeBattle?.status === 'ONGOING' &&
    !scopedAuthoritativeBattle.pendingSwitchFor
  const needsSwitch = scopedAuthoritativeBattle?.pendingSwitchFor === rawMe?.playerId
  const presentedNeedsSwitch = presentedBattle?.pendingSwitchFor === rawMe?.playerId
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
    if (!presentedBattle || !rawMe) {
      setActionMode('COMMAND')
      return
    }
    if (presentedBattle.status === 'COMPLETED') {
      setActionMode('COMMAND')
      return
    }
    if (presentedBattle.pendingSwitchFor === rawMe.playerId) {
      setActionMode('SWITCH')
      return
    }
    setActionMode((current) => (current === 'SWITCH' ? 'COMMAND' : current))
  }, [presentedBattle, rawMe])

  useEffect(() => {
    if (notificationInProgress) {
      return
    }
    if (!pendingActionModeRef.current) {
      return
    }
    setActionMode(pendingActionModeRef.current)
    pendingActionModeRef.current = null
  }, [notificationInProgress])

  const runAction = async (action: () => Promise<BattleState>, onError?: () => void) => {
    setBusy(true)
    dispatch({ type: 'ERROR_CLEAR' })
    try {
      const next = await action()
      const shouldUseHttpFallback = !battleSocketConnected
      if (shouldUseHttpFallback) {
        dispatch({ type: 'SNAPSHOT_RECEIVED', battle: next })

        // Wild battles return the initiating action snapshot first; when socket is unavailable,
        // fetch the latest persisted snapshot so the wild follow-up turn still appears.
        const expectsWildFollowUp =
          next.status === 'ONGOING' && !next.pendingSwitchFor && next.turnPlayerId.startsWith('wild:')
        if (expectsWildFollowUp) {
          try {
            const latest = await getBattle(next.battleId)
            dispatch({ type: 'SNAPSHOT_RECEIVED', battle: latest })
          } catch {
            // Keep primary action state visible even if follow-up refresh fails transiently.
          }
        }
      }
      const nextMode: BattleActionMode = rawMe && next.pendingSwitchFor === rawMe.playerId ? 'SWITCH' : 'COMMAND'
      if (notificationInProgressRef.current) {
        pendingActionModeRef.current = nextMode
      } else {
        setActionMode(nextMode)
      }
    } catch (err) {
      onError?.()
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
      if (forfeitFirst && scopedAuthoritativeBattle && rawMe && scopedAuthoritativeBattle.status !== 'COMPLETED') {
        await forfeitBattle(scopedAuthoritativeBattle.battleId)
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
    if (!scopedAuthoritativeBattle || !rawMe || scopedAuthoritativeBattle.status === 'COMPLETED') {
      await transitionBackToWorld(false)
      return
    }

    await transitionBackToWorld(true)
  }

  const interactionBusy = busy || notificationInProgress
  const typingText = activeNotification ? activeNotification.text.slice(0, typedChars) : ''
  const isTyping = Boolean(activeNotification) && typedChars < (activeNotification?.text.length ?? 0)

  return (
    <main className="battle-layout">
      <section className="battle-scene">
        <BattleNotificationTicker visible={Boolean(activeNotification)} typedText={typingText} isTyping={isTyping} />

        {view.error && <p className="battle-error">{view.error}</p>}
        {!presentedBattle && <p className="battle-muted">Loading battle...</p>}

        {presentedBattle && (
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
                      needsSwitch={Boolean(presentedNeedsSwitch)}
                      isCompleted={presentedBattle.status === 'COMPLETED'}
                      hasActiveTerm={Boolean(myActiveTerm)}
                      logOpen={isLogOpen}
                      onOpenFight={() => setActionMode('FIGHT')}
                      onOpenSwitch={() => setActionMode('SWITCH')}
                      onForfeit={handleForfeitToWorld}
                      onToggleLog={() => setIsLogOpen((current) => !current)}
                    />
                  ) : null}

                  {actionMode === 'FIGHT' && !presentedNeedsSwitch ? (
                    <BattleMoveGrid
                      moves={myActiveTerm.moves}
                      disabled={
                        !hasAuthoritativeSide ||
                        !isMyTurn ||
                        interactionBusy ||
                        scopedAuthoritativeBattle?.status === 'COMPLETED'
                      }
                      onSelectMove={(moveId) => {
                        if (!rawMe || !scopedAuthoritativeBattle) return
                        const move = myActiveTerm.moves.find((entry) => entry.moveId === moveId)
                        const moveName = move?.name ?? 'an ability'
                        const seq = localNotificationSeqRef.current
                        localNotificationSeqRef.current += 1
                        const localNotification = createLocalMoveNotification(
                          moveName,
                          `${scopedAuthoritativeBattle.battleId}:${seq}`,
                        )
                        queueLocalActionNotification(localNotification)
                        localMoveSuppressionsRef.current.push(moveName)
                        void runAction(() => submitMove(scopedAuthoritativeBattle.battleId, moveId), () => {
                          localMoveSuppressionsRef.current.pop()
                        })
                      }}
                      onBack={() => setActionMode('COMMAND')}
                    />
                  ) : null}

                  {actionMode === 'SWITCH' ? (
                    <BattleSwitchPanel
                      terms={me.terms}
                      activeTermId={rawMyActiveTerm?.ownedTermId ?? myActiveTerm.ownedTermId}
                      disabled={
                        !hasAuthoritativeSide ||
                        interactionBusy ||
                        scopedAuthoritativeBattle?.status === 'COMPLETED' ||
                        (!needsSwitch && !isMyTurn)
                      }
                      disabledTermIDs={disabledSwitchTermIDs}
                      forceMode={Boolean(presentedNeedsSwitch)}
                      onSelectTerm={(termId) => {
                        if (!rawMe || !scopedAuthoritativeBattle) return
                        const term = rawMe.terms.find((entry) => entry.ownedTermId === termId)
                        const termName = term?.name ?? 'a term'
                        const seq = localNotificationSeqRef.current
                        localNotificationSeqRef.current += 1
                        const localNotification = createLocalSwitchNotification(
                          termName,
                          `${scopedAuthoritativeBattle.battleId}:${seq}`,
                        )
                        queueLocalActionNotification(localNotification)
                        localSwitchSuppressionsRef.current.push(termName)
                        void runAction(() => selectActiveTerm(scopedAuthoritativeBattle.battleId, termId), () => {
                          localSwitchSuppressionsRef.current.pop()
                        })
                      }}
                      onBack={() => setActionMode('COMMAND')}
                    />
                  ) : null}
                </section>
              ) : null}
            </section>

            <BattleLogPanel
              events={presentedBattle.events}
              open={isLogOpen}
              onToggle={() => setIsLogOpen((current) => !current)}
            />
          </>
        )}
      </section>
    </main>
  )
}
