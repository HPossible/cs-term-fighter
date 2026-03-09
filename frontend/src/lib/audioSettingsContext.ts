import { createContext, type Dispatch, type SetStateAction } from 'react'

export type AudioSettingsContextValue = {
  muted: boolean
  volume: number
  setMuted: Dispatch<SetStateAction<boolean>>
  setVolume: Dispatch<SetStateAction<number>>
}

export const AudioSettingsContext = createContext<AudioSettingsContextValue | null>(null)
