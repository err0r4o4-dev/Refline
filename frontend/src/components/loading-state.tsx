export function LoadingState({ label }: { label: string }) {
  return <div role="status" className="loading-state"><span className="loading-spinner" aria-hidden="true"/><span className="visually-hidden">{label}</span></div>;
}
