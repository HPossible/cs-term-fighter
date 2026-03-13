import type { BattleSideState, BattleTermState } from '../../types/battle'
import { fallbackTermImageUrl, resolveTermImageUrl } from '../../lib/termImage'

type ActiveTermPanelProps = {
  label: string
  side: BattleSideState | null
  activeTerm: BattleTermState | null
  emptyMessage?: string
}

function hpPercent(term: BattleTermState): number {
  if (term.maxHp <= 0) {
    return 0
  }
  return Math.max(0, Math.min(100, (term.hp / term.maxHp) * 100))
}

function displayHp(value: number): number {
  return Math.max(0, Math.round(value))
}

const PLACEHOLDER_IMAGE = fallbackTermImageUrl()

export function ActiveTermPanel({ label, side, activeTerm, emptyMessage }: ActiveTermPanelProps) {
  const imageSrc = activeTerm ? resolveTermImageUrl(activeTerm.imageUrl, activeTerm.termKey, activeTerm.name) : PLACEHOLDER_IMAGE

  return (
    <article className="battle-side-card">
      <h2>{label}</h2>
      {side ? (
        <>
          <p>
            {side.username} (<code>{side.playerId}</code>)
          </p>
          <p>
            Elo: {side.currentElo} (start {side.startingElo})
          </p>
          {activeTerm ? (
            <div className="battle-active-term">
              <div className="battle-term-head">
                <img
                  key={`${activeTerm.ownedTermId}:${imageSrc}`}
                  className="battle-term-image"
                  src={imageSrc}
                  alt={activeTerm.name}
                  onError={(event) => {
                    const image = event.currentTarget
                    image.onerror = null
                    image.src = PLACEHOLDER_IMAGE
                  }}
                />
                <div>
                  <h3>{activeTerm.nickname || activeTerm.name}</h3>
                  <p className="battle-muted">
                    Lv {activeTerm.level}
                    {activeTerm.rarity ? ` | ${activeTerm.rarity}` : ''}
                    {activeTerm.termKey ? ` | ${activeTerm.termKey}` : ''}
                  </p>
                  <p className="battle-muted">XP: {activeTerm.xp}</p>
                </div>
              </div>
              <p>
                HP: {displayHp(activeTerm.hp)}/{activeTerm.maxHp}
              </p>
              <div className="battle-hp-bar">
                <div style={{ width: `${hpPercent(activeTerm)}%` }} />
              </div>
              <p>Power: {activeTerm.power}</p>
            </div>
          ) : (
            <p className="battle-muted">No active term</p>
          )}
        </>
      ) : (
        <p className="battle-muted">{emptyMessage ?? 'No player data'}</p>
      )}
    </article>
  )
}
