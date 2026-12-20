// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { th } from '@/lib/i18n/messages/th';
import Login from './page';

vi.mock('next/headers',()=>({cookies:async()=>({get:(name:string)=>name==='refline-locale'?{value:'th'}:undefined})}));
beforeEach(()=>{vi.stubEnv('APP_ORIGIN','http://localhost:3100');vi.stubEnv('API_INTERNAL_URL','http://127.0.0.1:8100');});
afterEach(()=>{cleanup();vi.unstubAllEnvs();});

it('renders sign-in and its errors in Thai when the locale cookie is th',async()=>{
  render(await Login({searchParams:Promise.resolve({error:'oauth_denied'})}));
  expect(screen.getByRole('button',{name:th['login.continue']})).toBeTruthy();
  expect(screen.getByRole('alert').textContent).toBe(th['login.error.oauth_denied']);
});
