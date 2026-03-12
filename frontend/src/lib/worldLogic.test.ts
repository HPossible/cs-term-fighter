import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { WorldConfig, WorldPlayer } from '../types/world.js'
import {
  clampPosition,
  clientToWorldPoint,
  DEFAULT_STEP_DURATION_MS,
  findNearestSelectablePlayer,
  generateTerrain,
  getStepDurationMs,
  isWalkable,
  tileKey,
} from './worldLogic.js'

const WORLD: WorldConfig = { width: 40, height: 24, tileSize: 28 }

describe('worldLogic', () => {
  it('clamps positions to world bounds', () => {
    assert.deepEqual(clampPosition({ x: -2, y: 100 }, WORLD), { x: 0, y: 23 })
    assert.deepEqual(clampPosition({ x: 8, y: 9 }, WORLD), { x: 8, y: 9 })
  })

  it('formats tile keys from positions', () => {
    assert.equal(tileKey({ x: 3, y: 9 }), '3,9')
  })

  it('marks water and bridges as walkable but trees and rocks as blocked', () => {
    assert.equal(isWalkable('water'), true)
    assert.equal(isWalkable('bridge'), true)
    assert.equal(isWalkable('tree'), false)
    assert.equal(isWalkable('rock'), false)
  })

  it('uses uniform movement duration across terrain types', () => {
    assert.equal(getStepDurationMs('water'), DEFAULT_STEP_DURATION_MS)
    assert.equal(getStepDurationMs('path'), DEFAULT_STEP_DURATION_MS)
    assert.equal(getStepDurationMs('tall_grass'), DEFAULT_STEP_DURATION_MS)
  })

  it('generates world-sized terrain with expected key features', () => {
    const terrain = generateTerrain(WORLD)
    assert.equal(terrain.length, WORLD.width * WORLD.height)

    const counts = terrain.reduce<Record<string, number>>((acc, tile) => {
      acc[tile.type] = (acc[tile.type] ?? 0) + 1
      return acc
    }, {})
    assert.ok((counts.path ?? 0) > 0)
    assert.ok((counts.water ?? 0) > 0)
    assert.ok((counts.bridge ?? 0) > 0)
    assert.ok((counts.tall_grass ?? 0) > 0)
    assert.ok((counts.tree ?? 0) > 0)

    const pathY1 = Math.floor(WORLD.height * 0.35)
    const pathY2 = Math.floor(WORLD.height * 0.36)
    const pathY3 = Math.floor(WORLD.height * 0.58)
    const pathX1 = Math.floor(WORLD.width * 0.4)
    const pathX2 = Math.floor(WORLD.width * 0.41)
    for (const tile of terrain) {
      const onMainPath =
        tile.y === pathY1 || tile.y === pathY2 || tile.y === pathY3 || tile.x === pathX1 || tile.x === pathX2
      if (onMainPath) {
        assert.notEqual(tile.type, 'water')
      }
    }
  })

  it('converts client coordinates to world coordinates with canvas scaling', () => {
    const point = clientToWorldPoint(
      250,
      150,
      { left: 100, top: 50, width: 300, height: 200 },
      { width: 600, height: 400 },
      { x: 84, y: 42 },
    )
    assert.deepEqual(point, { x: 384, y: 242 })
  })

  it('returns null for coordinate conversion when rect dimensions are zero', () => {
    const point = clientToWorldPoint(
      10,
      20,
      { left: 0, top: 0, width: 0, height: 100 },
      { width: 600, height: 400 },
      { x: 0, y: 0 },
    )
    assert.equal(point, null)
  })

  it('finds the nearest selectable non-self player within click radius', () => {
    const players: WorldPlayer[] = [
      {
        id: 'you',
        username: 'You',
        elo: 1200,
        color: '#fff',
        position: { x: 5, y: 5 },
        isSelf: true,
      },
      {
        id: 'p1',
        username: 'Alpha',
        elo: 1300,
        color: '#0ff',
        position: { x: 8, y: 8 },
      },
      {
        id: 'p2',
        username: 'Beta',
        elo: 1250,
        color: '#f0f',
        position: { x: 9, y: 8 },
      },
    ]

    const picked = findNearestSelectablePlayer(players, { x: 8.4 * 28, y: 8.5 * 28 }, 28)
    assert.equal(picked?.id, 'p1')
  })

  it('never returns self player even when clicking exactly on self tile', () => {
    const players: WorldPlayer[] = [
      {
        id: 'you',
        username: 'You',
        elo: 1200,
        color: '#fff',
        position: { x: 5, y: 5 },
        isSelf: true,
      },
    ]

    const picked = findNearestSelectablePlayer(players, { x: 5.5 * 28, y: 5.5 * 28 }, 28)
    assert.equal(picked, null)
  })
})
