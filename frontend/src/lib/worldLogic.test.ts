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
  WATER_STEP_DURATION_MS,
} from './worldLogic.js'

const WORLD: WorldConfig = { width: 40, height: 24, tileSize: 28 }

describe('worldLogic', () => {
  it('clamps positions to world bounds', () => {
    assert.deepEqual(clampPosition({ x: -2, y: 100 }, WORLD), { x: 0, y: 23 })
    assert.deepEqual(clampPosition({ x: 8, y: 9 }, WORLD), { x: 8, y: 9 })
  })

  it('marks water as walkable but trees and rocks as blocked', () => {
    assert.equal(isWalkable('water'), true)
    assert.equal(isWalkable('tree'), false)
    assert.equal(isWalkable('rock'), false)
  })

  it('uses slower movement duration in water', () => {
    assert.equal(getStepDurationMs('water'), WATER_STEP_DURATION_MS)
    assert.equal(getStepDurationMs('path'), DEFAULT_STEP_DURATION_MS)
    assert.equal(getStepDurationMs('tall_grass'), DEFAULT_STEP_DURATION_MS)
  })

  it('generates world-sized terrain with expected key features', () => {
    const terrain = generateTerrain(WORLD)
    assert.equal(terrain.length, WORLD.width * WORLD.height)

    const byKey = new Map(terrain.map((t: { x: number; y: number; type: string }) => [`${t.x},${t.y}`, t.type]))
    assert.equal(byKey.get('20,11'), 'path')
    assert.equal(byKey.get('29,7'), 'water')
    assert.equal(byKey.get('6,6'), 'path')
    assert.equal(byKey.get('34,20'), 'path')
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
