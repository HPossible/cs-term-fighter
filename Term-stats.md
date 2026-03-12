# Term Stats Formulas

This document summarizes the current term/move stat formulas implemented in the codebase.

## Level and XP

- Level bounds: `1..5`
- XP bounds: `0..300`
- XP needed to level from `A` to `A+1`: `10 * (A^2)`
- Cumulative XP thresholds:
  - `L1 = 0`
  - `L2 = 10`
  - `L3 = 50`
  - `L4 = 140`
  - `L5 = 300`

## Term Stats

- Max HP:
  - `maxHp = randInt(40*level, 50*level)`
- Term Power:
  - `termPower = randInt(5, 15) + randInt(10, 15) * level`

## Move (Utility) Stats

- Move Power:
  - `movePower = randInt(5, 15) + randInt(10, 15) * level`
- Move Accuracy:
  - `accuracy = randInt(50, 60) + randInt(3, 8) * level`
  - Capped at `100`
- Allowed usage (`remaining`):
  - `remaining = level + 1`

## Damage Formula

Battle damage is computed as:

`damage = floor(movePower + 0.35 * attackerTermPower - 0.20 * defenderTermPower)`

with a minimum of:

`damage >= 1`

## Wild Battle XP Reward

On wild-battle win:

`X = (winnerCurrentTermLevel + wildLevel) * randInt(2, 4)`

Each participating player term receives `+X` XP (subject to XP cap rules above).

## Determinism Note

- Random values above are deterministic seeded rolls in code (not rerolled every turn).
- Values are stable for a given term/encounter seed and level.
