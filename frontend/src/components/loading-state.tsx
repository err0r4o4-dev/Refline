export function LoadingState({ label, inline }: { label: string; inline?: boolean }) {
  return <div role="status" className="loading-state" data-inline={inline||undefined}><span className="loading-spinner" aria-hidden="true"/><span className="visually-hidden">{label}</span></div>;
}
