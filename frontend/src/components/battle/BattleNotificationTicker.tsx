type BattleNotificationTickerProps = {
  visible: boolean
  typedText: string
  isTyping: boolean
}

export function BattleNotificationTicker({ visible, typedText, isTyping }: BattleNotificationTickerProps) {
  if (!visible) {
    return null
  }

  return (
    <section className="battle-notification-ticker" aria-live="polite" role="status">
      <h3>Battle Update</h3>
      <p>
        {typedText}
        {isTyping ? <span className="battle-notification-caret" aria-hidden="true" /> : null}
      </p>
    </section>
  )
}
