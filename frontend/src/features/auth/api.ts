import type { components } from '@/lib/api-types';

export type Profile = components['schemas']['Me'];
export type Theme = components['schemas']['ProfileUpdate']['theme'];
export type Workspace = components['schemas']['Workspace'];
export type WorkspacePage = components['schemas']['WorkspacePage'];
export type WorkspaceCreate = components['schemas']['WorkspaceCreate'];

export class APIError extends Error {
  constructor(public readonly status:number,message:string) { super(message); }
}

export async function api<T>(path:string,options?:{method?:string;body?:unknown;csrf?:string}):Promise<T> {
  const headers=new Headers();
  if (options?.body!==undefined) headers.set('Content-Type','application/json');
  if (options?.csrf) headers.set('X-CSRF-Token',options.csrf);
  const response=await fetch(`/api/v1/${path}`,{method:options?.method??'GET',headers,body:options?.body===undefined?undefined:JSON.stringify(options.body),credentials:'same-origin',cache:'no-store'});
  if (!response.ok) {
    const fallback='Something went wrong. Please try again.';
    let message=fallback;
    if (response.headers.get('content-type')?.includes('application/json')) {
      try { const body:unknown=await response.json();if (typeof body==='object' && body!==null && 'message' in body && typeof body.message==='string') message=body.message; } catch { }
    }
    throw new APIError(response.status,message);
  }
  if (response.status===204) return undefined as T;
  return await response.json() as T;
}

// Signing in again in another tab rotates the session and its CSRF token. The server rejects a stale token
// before doing any work, so one retry with the new token is safe for the same user.
export async function withCurrentSession<T>(profile:Profile,onProfile:(profile:Profile)=>void,request:(csrf:string)=>Promise<T>):Promise<T> {
  try { return await request(profile.csrf_token); } catch (error) {
    if (!(error instanceof APIError) || error.status!==403) throw error;
    const current=await api<Profile>('me');
    if (current.user.id!==profile.user.id) throw new APIError(401,'Signed in as a different user');
    if (current.csrf_token===profile.csrf_token) throw error;
    onProfile(current);
    return await request(current.csrf_token);
  }
}
