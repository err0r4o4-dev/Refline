// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { PanelProps } from '../auth/api';
import { GitHubManagementDialog } from './github-management-dialog';

const props: Pick<PanelProps, 'workspaceId' | 'profile' | 'onProfile'> = {
  workspaceId: '019abc00-0000-7000-8000-000000000002',
  profile: { user: { id: '019abc00-0000-7000-8000-000000000001', github_id: '123', username: 'owner', avatar_url: null }, csrf_token: 'fixture-csrf', theme: 'system' },
  onProfile: vi.fn(),
};

beforeEach(() => {
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', { configurable: true, value: function(this: HTMLDialogElement) { this.setAttribute('open', ''); } });
  Object.defineProperty(HTMLDialogElement.prototype, 'close', { configurable: true, value: function(this: HTMLDialogElement) { this.removeAttribute('open'); } });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal');
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'close');
});

it('previews who loses access before enabling, then applies on confirmation', async () => {
  const bodies: unknown[] = [];
  vi.stubGlobal('fetch', vi.fn(async (_path: RequestInfo | URL, options?: RequestInit) => {
    const body = JSON.parse(String(options?.body)) as { apply: boolean };
    bodies.push(body);
    return Response.json({ applied: body.apply, pending_invitations: 2, sent_invitations: 1, removed: [{ user_id: 'u1', username: 'invited-only', role: 'member', new_role: null }], added: [{ username: 'newbie', new_role: 'viewer' }], changed: [{ user_id: 'u2', username: 'dev', role: 'admin', new_role: 'viewer' }] });
  }));
  const onClose = vi.fn();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const invalidated: unknown[] = [];
  const invalidate = client.invalidateQueries.bind(client);
  client.invalidateQueries = (filters, options) => { invalidated.push(filters?.queryKey); return invalidate(filters, options); };
  render(<QueryClientProvider client={client}><GitHubManagementDialog {...props} onClose={onClose}/></QueryClientProvider>);
  expect(await screen.findByText(/invited-only/)).toBeTruthy();
  expect(screen.getByText(/dev · Admin → Viewer/)).toBeTruthy();
  expect(screen.getByText(/newbie · Viewer/)).toBeTruthy();
  expect(screen.getByText(/2 open invitations will be revoked/)).toBeTruthy();
  expect(screen.getByText(/1 of them may already be active on GitHub/)).toBeTruthy();
  expect(bodies).toEqual([{ apply: false }]);
  expect(onClose).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Enable GitHub membership' }));
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(bodies).toEqual([{ apply: false }, { apply: true }]);
  expect(invalidated).toContainEqual(['workspace', props.profile.user.id, props.workspaceId]);
});

it('drops the shown preview when applying fails so the owner re-previews first', async () => {
  vi.stubGlobal('fetch', vi.fn(async (_path: RequestInfo | URL, options?: RequestInit) => {
    const body = JSON.parse(String(options?.body)) as { apply: boolean };
    if (body.apply) return Response.json({ code: 'provider_failure', message: 'GitHub is unavailable' }, { status: 502 });
    return Response.json({ applied: false, removed: [{ user_id: 'u1', username: 'invited-only', role: 'member', new_role: null }], changed: [], added: [], pending_invitations: 0, sent_invitations: 0 });
  }));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(<QueryClientProvider client={client}><GitHubManagementDialog {...props} onClose={vi.fn()}/></QueryClientProvider>);
  fireEvent.click(await screen.findByRole('button', { name: 'Enable GitHub membership' }));
  expect(await screen.findByText('GitHub is unavailable')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Enable GitHub membership' })).toBeNull();
  expect(screen.queryByText(/invited-only/)).toBeNull();
});

it.each([['danger-button', [{ user_id: 'u1', username: 'invited-only', role: 'member', new_role: null }]], ['primary-button', []]])('confirms with a %s depending on whether people lose access', async (style, removed) => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({ applied: false, removed, changed: [], added: [], pending_invitations: 0, sent_invitations: 0 })));
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><GitHubManagementDialog {...props} onClose={vi.fn()}/></QueryClientProvider>);
  expect((await screen.findByRole('button', { name: 'Enable GitHub membership' })).className).toBe(style);
});
