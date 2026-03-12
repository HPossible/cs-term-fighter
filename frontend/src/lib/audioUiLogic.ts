export function clampAudioVolume(value: number): number {
  return Math.max(0, Math.min(value, 1))
}

export function toggleMuted(current: boolean): boolean {
  return !current
}

export function volumePercentToUnit(percent: number): number {
  return clampAudioVolume(percent / 100)
}
