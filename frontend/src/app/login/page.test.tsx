// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import Login from './page';

beforeEach(()=>{vi.stubEnv('APP_ORIGIN','http://localhost:3100');vi.stubEnv('API_INTERNAL_URL','http://127.0.0.1:8100');});
afterEach(()=>{cleanup();vi.unstubAllEnvs();});

it('starts sign-in on the canonical origin so the callback receives its cookie',async()=>{
  render(await Login({searchParams:Promise.resolve({})}));
  expect(screen.getByRole('button',{name:'Continue with GitHub'}).closest('form')?.getAttribute('action')).toBe('http://localhost:3100/api/v1/auth/github');
});

it.each([
  ['oauth_denied','GitHub sign-in was cancelled. You can try again.'],
  ['oauth_expired','Your sign-in request is invalid or has expired. Please try again.'],
  ['oauth_failed','GitHub sign-in is temporarily unavailable. Please try again shortly.'],
])('explains %s and allows another sign-in',async(error,message)=>{
  render(await Login({searchParams:Promise.resolve({error})}));
  expect(screen.getByRole('alert').textContent).toBe(message);
  expect(screen.getByRole('button',{name:'Continue with GitHub'})).toBeTruthy();
});

it.each([undefined,'constructor','<b>injected</b>',['oauth_denied','oauth_failed']])('ignores unknown error %s',async error=>{
  render(await Login({searchParams:Promise.resolve({error})}));
  expect(screen.queryByRole('alert')).toBeNull();
});
