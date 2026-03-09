import { useMemo, useState, type ReactNode } from 'react'
import { AudioSettingsContext, type AudioSettingsContextValue } from './audioSettingsContext'

export function AudioSettingsProvider({ children }: { children: ReactNode }) {
  const [muted, setMuted] = useState(false)
  const [volume, setVolume] = useState(0.45)

  const value = useMemo<AudioSettingsContextValue>(
    () => ({
      muted,
      volume,
      setMuted,
      setVolume,
    }),
    [muted, volume],
  )

  return <AudioSettingsContext.Provider value={value}>{children}</AudioSettingsContext.Provider>
}
