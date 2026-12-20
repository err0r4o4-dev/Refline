import Link from 'next/link';

export function Unavailable() {
  return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">Unable to load your workspace</h1><p className="foundation-description">Please try again.</p><Link className="primary-button" href="/workspaces">Retry</Link></section></main>;
}
