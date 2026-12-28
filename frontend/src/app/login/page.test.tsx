// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import Login from './page';

const session=vi.hoisted(()=>({value:undefined as string|undefined}));
const redirect=vi.hoisted(()=>vi.fn((path:string)=>{throw new Error(`redirect:${path}`);}));
vi.mock('next/navigation',()=>({redirect}));
vi.mock('next/headers',()=>({cookies:async()=>({get:(name:string)=>name==='refline_session'&&session.value?{name,value:session.value}:undefined})}));

beforeEach(()=>{vi.stubEnv('APP_ORIGIN','http://localhost:3100');vi.stubEnv('API_INTERNAL_URL','http://127.0.0.1:8100');});
afterEach(()=>{cleanup();vi.unstubAllEnvs();vi.unstubAllGlobals();redirect.mockClear();session.value=undefined;});

it('starts sign-in on the canonical origin so the callback receives its cookie',async()=>{
  render(await Login({searchParams:Promise.resolve({})}));
  expect(screen.getByRole('button',{name:'Continue with GitHub'}).closest('form')?.getAttribute('action')).toBe('http://localhost:3100/api/v1/auth/github');
});

it.each([
  ['oauth_denied','The GitHub sign-in was cancelled. Please try again.'],
  ['oauth_expired','Your sign-in request is invalid or has expired. Please try again.'],
  ['oauth_failed','GitHub sign-in is temporarily unavailable. Please try again later.'],
])('explains %s and allows another sign-in',async(error,message)=>{
  render(await Login({searchParams:Promise.resolve({error})}));
  expect(screen.getByRole('alert').textContent).toBe(message);
  expect(screen.getByRole('button',{name:'Continue with GitHub'})).toBeTruthy();
});

it.each([undefined,'constructor','<b>injected</b>',['oauth_denied','oauth_failed']])('ignores unknown error %s',async error=>{
  render(await Login({searchParams:Promise.resolve({error})}));
  expect(screen.queryByRole('alert')).toBeNull();
});

it('sends a signed-in user to the workspaces instead of the sign-in page',async()=>{
  session.value='valid';
  const fetcher=vi.fn(async()=>Response.json({}));
  vi.stubGlobal('fetch',fetcher);
  await expect(Login({searchParams:Promise.resolve({})})).rejects.toThrow('redirect:/workspaces');
  expect(fetcher).toHaveBeenCalledWith(new URL('http://127.0.0.1:8100/api/v1/me'),expect.objectContaining({headers:{cookie:'refline_session=valid'}}));
});

it.each([
  ['the session cookie has expired',async()=>new Response(null,{status:401})],
  ['the API is unavailable',async()=>{throw new TypeError('offline');}],
])('keeps the sign-in page when %s',async(_,fetcher)=>{
  session.value='stale';
  vi.stubGlobal('fetch',vi.fn(fetcher));
  render(await Login({searchParams:Promise.resolve({})}));
  expect(screen.getByRole('button',{name:'Continue with GitHub'})).toBeTruthy();
  expect(redirect).not.toHaveBeenCalled();
});

// GitHub can revoke its authorization while the Refline session stays valid. Redirecting then would loop.
it.each([
  ['the user came to authorize GitHub again',{reauthorize:'1'}],
  ['a new authorization failed',{error:'oauth_denied'}],
])('keeps the sign-in page with a valid session when %s',async(_,searchParams)=>{
  session.value='valid';
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({})));
  render(await Login({searchParams:Promise.resolve(searchParams)}));
  expect(screen.getByRole('button',{name:'Continue with GitHub'})).toBeTruthy();
});

// The API checks the session before it counts the request, so a 429 also means that the user is signed in.
it('sends a signed-in user over the request limit to the workspaces',async()=>{
  session.value='valid';
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({code:'rate_limited'},{status:429})));
  await expect(Login({searchParams:Promise.resolve({})})).rejects.toThrow('redirect:/workspaces');
});

it('still redirects a signed-in user with an unknown error code',async()=>{
  session.value='valid';
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({})));
  await expect(Login({searchParams:Promise.resolve({error:'constructor'})})).rejects.toThrow('redirect:/workspaces');
});

const board='/workspaces/019abc00-0000-7000-8000-000000000002/board?q=login';
const destination=()=>document.querySelector<HTMLInputElement>('input[name="return_to"]')?.value;

it.each([
  [board,board],
  [undefined,'/workspaces'],
  ['https://attacker.invalid','/workspaces'],
  ['//attacker.invalid','/workspaces'],
  [[board,board],'/workspaces'],
])('returns to a safe page for %j',async(return_to,expected)=>{
  const {unmount}=render(await Login({searchParams:Promise.resolve({return_to})}));
  expect(destination()).toBe(expected);
  unmount();
  session.value='valid';
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({})));
  await expect(Login({searchParams:Promise.resolve({return_to})})).rejects.toThrow(`redirect:${expected}`);
});

it('keeps the destination while the user authorizes GitHub again',async()=>{
  session.value='valid';
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({})));
  render(await Login({searchParams:Promise.resolve({reauthorize:'1',return_to:board})}));
  expect(destination()).toBe(board);
});
