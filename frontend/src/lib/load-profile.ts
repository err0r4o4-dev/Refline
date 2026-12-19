import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import type { Profile } from '@/features/auth/api';
import { readServerConfig } from '@/lib/server-config';

// Redirects to sign-in without a valid session and returns undefined when the API is unavailable.
export async function loadProfile():Promise<Profile|undefined> {
  const jar=await cookies();
  const session=jar.get('__Host-refline_session')??jar.get('refline_session');
  if (!session) redirect('/login');
  let response:Response|undefined;
  try {
    const {apiOrigin}=readServerConfig(process.env);
    response=await fetch(new URL('/api/v1/me',apiOrigin),{headers:{cookie:`${session.name}=${session.value}`},cache:'no-store',redirect:'error',signal:AbortSignal.timeout(5000)});
  } catch { }
  if (response?.status===401) redirect('/login');
  if (!response?.ok) return undefined;
  return await response.json() as Profile;
}
