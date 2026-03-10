export type GridPosition = {
  x: number
  y: number
}

export type WorldConfig = {
  width: number
  height: number
  tileSize: number
}

export type TileType = 'path' | 'grass' | 'tall_grass' | 'tree' | 'flower' | 'rock' | 'water' | 'bridge'

export type TerrainTile = {
  x: number
  y: number
  type: TileType
}

export type WorldPlayer = {
  id: string
  username: string
  elo: number
  avatarUrl?: string
  color: string
  position: GridPosition
  renderPosition?: GridPosition
  isSelf?: boolean
}

export type WorldEncounter = {
  id: string
  species: string
  level: number
  tile: GridPosition
}
