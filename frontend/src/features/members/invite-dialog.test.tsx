// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Invitation, PanelProps, Repository } from '../auth/api';
import { InviteDialog } from './invite-dialog';

const props: PanelProps = {
  workspaceId: '019abc00-0000-7000-8000-000000000002',
  role: 'owner',
  profile: { user: { id: '019abc00-0000-7000-8000-000000000001', github_id: '123', username: 'owner', avatar_url: null }, csrf_token: 'fixture-csrf', theme: 'system' },
  onProfile: vi.fn(),
};
const repository: Repository = {
  id: '019abc00-0000-7000-8000-000000000003', workspace_id: props.workspaceId, github_repo_id: '42',
  owner_name: 'acme', repo_name: 'api', default_branch: 'main', state: 'active', html_url: 'https://github.com/acme/api',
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

it('reconciles a pending invitation with the original request key', async () => {
  const invitation: Invitation = {
    id: '019abc00-0000-7000-8000-000000000004', workspace_id: props.workspaceId, github_username: 'dev', role: 'member', status: 'pending',
    repositories: [{ repository_id: repository.id, requested_permission: 'pull', state: 'unknown' }],
    created_at: '2026-12-20T00:00:00Z', expires_at: '2026-12-27T00:00:00Z',
  };
  const requests: { key: string | null; body: unknown }[] = [];
  vi.stubGlobal('fetch', vi.fn(async (_path: RequestInfo | URL, options?: RequestInit) => {
    if (options?.method !== 'POST') return Response.json({ items: [repository], next_cursor: null });
    requests.push({ key: new Headers(options.headers).get('Idempotency-Key'), body: options.body });
    return Response.json(requests.length === 1 ? invitation : { ...invitation, repositories: [{ ...invitation.repositories[0], state: 'granted' }] }, { status: 201 });
  }));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(<QueryClientProvider client={client}><InviteDialog {...props} roles={['admin', 'member', 'viewer']} onClose={vi.fn()}/></QueryClientProvider>);
  fireEvent.change(screen.getByLabelText('GitHub username'), { target: { value: 'dev' } });
  const access = within(await screen.findByRole('radiogroup', { name: 'acme/api' }));
  expect(access.getByRole<HTMLInputElement>('radio', { name: 'No access' }).checked).toBe(true);
  const role = within(screen.getByRole('radiogroup', { name: 'Workspace role' }));
  expect(role.getAllByRole<HTMLInputElement>('radio').map(item => [item.value, item.checked])).toEqual([['admin', false], ['member', true], ['viewer', false]]);
  fireEvent.click(screen.getByRole('button', { name: 'Send invitation' }));
  expect(await screen.findByText('Please select access to at least one repository')).toBeTruthy();
  expect(requests).toHaveLength(0);
  fireEvent.click(access.getByRole('radio', { name: 'Read' }));
  fireEvent.click(screen.getByRole('button', { name: 'Send invitation' }));
  expect(await screen.findByText(/Outcome unknown/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Refresh invitation' }));
  expect(await screen.findByText(/Access confirmed/)).toBeTruthy();
  expect(requests).toHaveLength(2);
  expect(requests[0].key).toBeTruthy();
  expect(requests[1]).toEqual(requests[0]);
  expect(JSON.parse(String(requests[0].body))).toEqual({ github_username: 'dev', role: 'member', repositories: [{ repository_id: repository.id, permission: 'pull' }] });
});

it('defaults single-repository GitHub-managed invitations to Write access and handles immediate acceptance', async () => {
  const accepted: Invitation = {
    id: '019abc00-0000-7000-8000-000000000005', workspace_id: props.workspaceId, github_username: 'friend', role: 'viewer', status: 'accepted',
    repositories: [{ repository_id: repository.id, requested_permission: 'push', state: 'granted' }],
    created_at: '2026-12-20T00:00:00Z', expires_at: '2026-12-27T00:00:00Z',
  };
  const bodies: unknown[] = [];
  vi.stubGlobal('fetch', vi.fn(async (_path: RequestInfo | URL, options?: RequestInit) => {
    if (options?.method !== 'POST') return Response.json({ items: [repository], next_cursor: null });
    bodies.push(JSON.parse(String(options.body)));
    return Response.json(accepted, { status: 201 });
  }));
  const onClose = vi.fn();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(<QueryClientProvider client={client}><InviteDialog {...props} githubManaged roles={['admin', 'member', 'viewer']} onClose={onClose}/></QueryClientProvider>);
  const access = within(await screen.findByRole('radiogroup', { name: 'acme/api' }));
  expect(access.getByRole<HTMLInputElement>('radio', { name: 'Write' }).checked).toBe(true);
  fireEvent.change(screen.getByLabelText('GitHub username'), { target: { value: 'friend' } });
  fireEvent.click(within(screen.getByRole('radiogroup', { name: 'Workspace role' })).getByRole('radio', { name: 'Viewer' }));
  fireEvent.click(screen.getByRole('button', { name: 'Send invitation' }));
  expect(await screen.findByText(/already had the requested GitHub access and has been added to this workspace/)).toBeTruthy();
  expect(bodies).toEqual([{ github_username: 'friend', role: 'viewer', repositories: [{ repository_id: repository.id, permission: 'push' }] }]);
});
