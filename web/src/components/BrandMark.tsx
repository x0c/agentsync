import agentSyncIcon from '../assets/icon.png'

export function AgentSyncMark({ className = 'h-6 w-6' }: { className?: string }) {
  return (
    <img
      src={agentSyncIcon}
      alt=""
      width={24}
      height={24}
      draggable={false}
      aria-hidden="true"
      className={`shrink-0 select-none ${className}`}
    />
  )
}
