// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import Home from './page';

it('renders the Refline foundation and links to both same-origin health endpoints', () => {
  render(<Home />);
  expect(screen.getByRole('heading', { name: 'Refline' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'API liveness' }).getAttribute('href')).toBe('/api/v1/health/live');
  expect(screen.getByRole('link', { name: 'Database readiness' }).getAttribute('href')).toBe('/api/v1/health/ready');
});
