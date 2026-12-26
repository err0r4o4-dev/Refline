import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import type { Profile } from '@/features/auth/api';
import { signInPath } from '@/lib/return-path';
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
  const response=await requestProfile(session);
  // The API checks the session before it counts the request, so a limited user has a valid session.
  return response?.ok===true||response?.status===429;
}

// Redirects to sign-in without a valid session. Returns 'limited' for a user over the request limit, and undefined when the
// API is unavailable. Neither may redirect to sign-in, because that page sends a signed-in user back.
// Sign-in returns to the destination, which must come from pageDestination.
export async function loadProfile(destination:string|null=null):Promise<Profile|'limited'|undefined> {
  const session=await sessionCookie();
  if (!session) redirect(signInPath(destination));
  const response=await requestProfile(session);
  if (response?.status===401) redirect(signInPath(destination));
  if (response?.status===429) return 'limited';
  if (!response?.ok) return undefined;
  return await response.json() as Profile;
}
