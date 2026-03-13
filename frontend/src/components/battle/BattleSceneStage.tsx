import type { BattleSideState, BattleTermState } from '../../types/battle'
import { fallbackTermImageUrl, resolveTermImageUrl } from '../../lib/termImage'
import { resolveBattleStatusCues } from '../../lib/battleStatusCues'

type BattleSceneStageProps = {
  me: BattleSideState | null
  opponent: BattleSideState | null
  myActiveTerm: BattleTermState | null
  opponentActiveTerm: BattleTermState | null
}

const PLACEHOLDER_IMAGE = fallbackTermImageUrl()

function hpPercent(term: BattleTermState): number {
  if (term.maxHp <= 0) {
    return 0
  }
  return Math.max(0, Math.min(100, (term.hp / term.maxHp) * 100))
}

function displayHp(value: number): number {
  return Math.max(0, Math.round(value))
}

function renderHud(
  side: BattleSideState | null,
  term: BattleTermState | null,
  tone: 'self' | 'opponent',
  showStatusCues: boolean,
) {
  if (!side || !term) {
    return (
      <div className={`battle-term-hud battle-term-hud-${tone}`}>
        <h3>No active term</h3>
        <p className="battle-muted">Waiting for battle side data.</p>
      </div>
    )
  }

  return (
    <div className={`battle-term-hud battle-term-hud-${tone}`}>
      <h3>{term.nickname || term.name}</h3>
      <p className="battle-hud-sub">
        {side.username} | Lv {term.level}
        {term.rarity ? ` | ${term.rarity}` : ''}
      </p>
      <div className="battle-hud-hp-row">
        <span>HP</span>
        <div className="battle-hud-hp-bar">
          <div style={{ width: `${hpPercent(term)}%` }} />
        </div>
      </div>
      <p className="battle-hud-sub">
        {displayHp(term.hp)}/{term.maxHp}
      </p>
      {showStatusCues ? (
        <div className="battle-status-cues" aria-label="Active status cues">
          {resolveBattleStatusCues(term).map((cue) => (
            <span key={cue.id} className="battle-status-cue" title={cue.tooltip}>
              {cue.label}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  )
}

export function BattleSceneStage({ me, opponent, myActiveTerm, opponentActiveTerm }: BattleSceneStageProps) {
  const opponentImageSrc = resolveTermImageUrl(opponentActiveTerm?.imageUrl, opponentActiveTerm?.termKey, opponentActiveTerm?.name)
  const selfImageSrc = resolveTermImageUrl(myActiveTerm?.imageUrl, myActiveTerm?.termKey, myActiveTerm?.name)

  return (
    <section className="battle-stage">
      <div className="battle-stage-glow" aria-hidden="true" />

      <article className="battle-combatant battle-combatant-opponent">
        {renderHud(opponent, opponentActiveTerm, 'opponent', true)}
        <img
          key={`opponent:${opponentActiveTerm?.ownedTermId ?? opponentActiveTerm?.termKey ?? opponentActiveTerm?.name ?? 'none'}:${opponentImageSrc}`}
          className="battle-sprite battle-sprite-opponent"
          src={opponentImageSrc}
          alt={opponentActiveTerm?.name || 'Opponent term'}
          onError={(event) => {
            const image = event.currentTarget
            image.onerror = null
            image.src = PLACEHOLDER_IMAGE
          }}
        />
        <div className="battle-ground battle-ground-opponent" aria-hidden="true" />
      </article>

      <article className="battle-combatant battle-combatant-self">
        {renderHud(me, myActiveTerm, 'self', true)}
        <img
          key={`self:${myActiveTerm?.ownedTermId ?? myActiveTerm?.termKey ?? myActiveTerm?.name ?? 'none'}:${selfImageSrc}`}
          className="battle-sprite battle-sprite-self"
          src={selfImageSrc}
          alt={myActiveTerm?.name || 'Your term'}
          onError={(event) => {
            const image = event.currentTarget
            image.onerror = null
            image.src = PLACEHOLDER_IMAGE
          }}
        />
        <div className="battle-ground battle-ground-self" aria-hidden="true" />
      </article>
    </section>
  )
}
