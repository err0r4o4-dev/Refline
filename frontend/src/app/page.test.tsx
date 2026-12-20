import { expect, it, vi } from 'vitest';

const redirect = vi.hoisted(() => vi.fn());
vi.mock('next/navigation', () => ({ redirect }));

import Home from './page';

it('redirects the root path to the login page', () => {
  Home();
  expect(redirect).toHaveBeenCalledWith('/login');
});
