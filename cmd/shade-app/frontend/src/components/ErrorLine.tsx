// The action may be the last thing in sight, with its error below the fold.
const reveal = (el: HTMLElement | null) => el?.scrollIntoView({ block: 'nearest' })

/** Why an action failed, beside the action. Without a message it takes no room. */
export function ErrorLine({ children }: { children?: string }) {
  if (!children) return null
  return (
    <p ref={reveal} role="alert" className="animate-enter text-[13px] leading-[18px] text-danger">
      {children}
    </p>
  )
}
