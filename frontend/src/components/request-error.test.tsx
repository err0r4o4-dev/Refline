// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import { APIError } from '@/features/auth/api';
import { RequestError } from './request-error';

afterEach(cleanup);

it('leads to a new GitHub authorization instead of the page that redirects signed-in users',()=>{
  render(<RequestError error={new APIError(401,'Sign in with GitHub again to continue','github_authorization_required')} onRetry={()=>{}}/>);
  expect(screen.getByRole('link',{name:'Sign in'}).getAttribute('href')).toBe('/login?reauthorize=1');
  expect(screen.queryByRole('button',{name:'Retry'})).toBeNull();
});

it('returns to the current board after signing in again',()=>{
  const error=new APIError(401,'Sign in','authentication_required');
  const link=()=>screen.getByRole('link',{name:'Sign in'}).getAttribute('href');
  window.history.replaceState(null,'','/workspaces/019abc00-0000-7000-8000-000000000002/board?q=login&utm_source=x');
  const {unmount}=render(<RequestError error={error}/>);
  expect(link()).toBe(`/login?reauthorize=1&return_to=${encodeURIComponent('/workspaces/019abc00-0000-7000-8000-000000000002/board?q=login')}`);
  unmount();
  window.history.replaceState(null,'','/workspaces');
  render(<RequestError error={error}/>);
  expect(link()).toBe('/login?reauthorize=1');
});
