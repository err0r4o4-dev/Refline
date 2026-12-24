import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { loadProfile } from './load-profile';

const redirect=vi.hoisted(()=>vi.fn((path:string)=>{throw new Error(`redirect:${path}`);}));
vi.mock('next/navigation',()=>({redirect}));
vi.mock('next/headers',()=>({cookies:async()=>({get:(name:string)=>name==='refline_session'?{name,value:'fixture'}:undefined})}));

const answer=(status:number)=>vi.stubGlobal('fetch',vi.fn(async()=>Response.json({theme:'dark'},{status})));

beforeEach(()=>{vi.stubEnv('APP_ORIGIN','http://localhost:3100');vi.stubEnv('API_INTERNAL_URL','http://127.0.0.1:8100');});
afterEach(()=>{vi.unstubAllEnvs();vi.unstubAllGlobals();redirect.mockClear();});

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
