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
