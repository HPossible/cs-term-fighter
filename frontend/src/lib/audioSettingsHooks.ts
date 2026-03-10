import { useContext } from 'react'
import { AudioSettingsContext, type AudioSettingsContextValue } from './audioSettingsContext.js'

export function useAudioSettings(): AudioSettingsContextValue {
  const value = useContext(AudioSettingsContext)
  if (!value) {
    throw new Error('useAudioSettings must be used within an AudioSettingsProvider')
  }
  return value
}
