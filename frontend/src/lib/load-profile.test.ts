import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { loadProfile } from './load-profile';

const redirect=vi.hoisted(()=>vi.fn((path:string)=>{throw new Error(`redirect:${path}`);}));
const session=vi.hoisted(()=>({value:'fixture' as string|undefined}));
vi.mock('next/navigation',()=>({redirect}));
vi.mock('next/headers',()=>({cookies:async()=>({get:(name:string)=>name==='refline_session'&&session.value?{name,value:session.value}:undefined})}));

const answer=(status:number)=>vi.stubGlobal('fetch',vi.fn(async()=>Response.json({theme:'dark'},{status})));

beforeEach(()=>{vi.stubEnv('APP_ORIGIN','http://localhost:3100');vi.stubEnv('API_INTERNAL_URL','http://127.0.0.1:8100');});
afterEach(()=>{vi.unstubAllEnvs();vi.unstubAllGlobals();redirect.mockClear();session.value='fixture';});

it('returns the profile of a valid session',async()=>{
  answer(200);
  expect(await loadProfile()).toEqual({theme:'dark'});
});

it('redirects to sign-in when the session has ended',async()=>{
  answer(401);
  await expect(loadProfile()).rejects.toThrow('redirect:/login');
});

// The sign-in page sends a limited user here, so a redirect back would loop.
it.each([[429,'limited'],[503,undefined]])('does not redirect after a %s response',async(status,expected)=>{
  answer(status);
  expect(await loadProfile()).toBe(expected);
  expect(redirect).not.toHaveBeenCalled();
});

const board='/workspaces/019abc00-0000-7000-8000-000000000002/board?q=login';

it('remembers the page when the session has ended',async()=>{
  answer(401);
  await expect(loadProfile(board)).rejects.toThrow(`redirect:/login?return_to=${encodeURIComponent(board)}`);
});

it('remembers the page without a session',async()=>{
  session.value=undefined;
  await expect(loadProfile(board)).rejects.toThrow(`redirect:/login?return_to=${encodeURIComponent(board)}`);
  await expect(loadProfile(null)).rejects.toThrow(/^redirect:\/login$/);
});

it.each([429,503])('stays on the page after a %s response',async status=>{
  answer(status);
  await loadProfile(board);
  expect(redirect).not.toHaveBeenCalled();
});
