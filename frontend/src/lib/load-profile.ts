import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import type { Profile } from '@/features/auth/api';
import { readServerConfig } from '@/lib/server-config';

// Returns undefined when the API is unavailable.
async function requestProfile(session:{name:string;value:string}):Promise<Response|undefined> {
  try {
    const {apiOrigin}=readServerConfig(process.env);
    return await fetch(new URL('/api/v1/me',apiOrigin),{headers:{cookie:`${session.name}=${session.value}`},cache:'no-store',redirect:'error',signal:AbortSignal.timeout(5000)});
  } catch { return undefined; }
}

async function sessionCookie() {
  const jar=await cookies();
  return jar.get('__Host-refline_session')??jar.get('refline_session');
}

// The API decides, because a cookie can outlive its session and redirecting on its presence alone would loop.
export async function hasSession():Promise<boolean> {
  const session=await sessionCookie();
  if (!session) return false;
  return (await requestProfile(session))?.ok===true;
}

// Redirects to sign-in without a valid session and returns undefined when the API is unavailable.
export async function loadProfile():Promise<Profile|undefined> {
  const session=await sessionCookie();
  if (!session) redirect('/login');
  const response=await requestProfile(session);
  if (response?.status===401) redirect('/login');
  if (!response?.ok) return undefined;
  return await response.json() as Profile;
}
