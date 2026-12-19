import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import Link from 'next/link';
import { readServerConfig } from '@/lib/server-config';
import type { Profile } from '@/features/auth/api';
import { WorkspaceScreen } from '@/features/workspace/workspace-screen';

export default async function Workspaces() {
  const jar=await cookies();
  const session=jar.get('__Host-refline_session')??jar.get('refline_session');
  if (!session) redirect('/login');
  let response:Response|undefined;
  try {
    const {apiOrigin}=readServerConfig(process.env);
    response=await fetch(new URL('/api/v1/me',apiOrigin),{headers:{cookie:`${session.name}=${session.value}`},cache:'no-store',redirect:'error',signal:AbortSignal.timeout(5000)});
  } catch { }
  if (response?.status===401) redirect('/login');
  if (!response?.ok) return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">Unable to load your workspace</h1><p className="foundation-description">Please try again.</p><Link className="primary-button" href="/workspaces">Retry</Link></section></main>;
  const profile=await response.json() as Profile;
  return <WorkspaceScreen initialProfile={profile}/>;
}
