// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { Member, PanelProps } from '../auth/api';
import { MembersPanel } from './members-panel';

const avatarUrl = 'https://avatars.githubusercontent.com/u/123?v=4';
const workspaceId = '019abc00-0000-7000-8000-000000000002';

function renderMember(avatar_url: string | null) {
  const user = { id: '019abc00-0000-7000-8000-000000000001', github_id: '123', username: 'owner', avatar_url };
  const member: Member = { workspace_id: workspaceId, role: 'owner', user, joined_at: '2026-12-20T00:00:00Z', has_signed_in: true };
  const props: PanelProps = { workspaceId, role: 'viewer', profile: { user, csrf_token: 'fixture-csrf', theme: 'system' }, onProfile: vi.fn() };
  vi.stubGlobal('fetch', vi.fn(async (path: RequestInfo | URL) => Response.json({ items: String(path).endsWith('/members') ? [member] : [], next_cursor: null })));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={client}><MembersPanel {...props}/></QueryClientProvider>);
  return screen.findByRole('img', { name: 'owner' });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it('shows the member profile picture', async () => {
  const avatar = await renderMember(avatarUrl);
  expect(avatar.querySelector('img')?.getAttribute('src')).toBe(avatarUrl);
  expect(avatar.textContent).toBe('');
});

it('shows initials when the member has no profile picture', async () => {
  const avatar = await renderMember(null);
  expect(avatar.querySelector('img')).toBeNull();
  expect(avatar.textContent).toBe('OW');
});

it('falls back to initials when the profile picture fails to load', async () => {
  const avatar = await renderMember(avatarUrl);
  const picture = avatar.querySelector('img');
  expect(picture).not.toBeNull();
  fireEvent.error(picture!);
  expect(avatar.querySelector('img')).toBeNull();
  expect(avatar.textContent).toBe('OW');
});

it('groups members by role and combines search with the role filter',async()=>{
  const user={id:'local-owner',github_id:'123',username:'owner',avatar_url:null};
  const rows=(['viewer','member','owner','admin','member'] as const).map((role,index)=>({
    workspace_id:workspaceId,role,user:{...user,id:`user-${index}`,username:`${role}-${index}`},
    joined_at:'2026-12-20T00:00:00Z',has_signed_in:true,
  }));
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({items:rows,next_cursor:null})));
  render(<QueryClientProvider client={new QueryClient()}><MembersPanel workspaceId={workspaceId} role="viewer" profile={{user,csrf_token:'fixture-csrf',theme:'system'}} onProfile={vi.fn()}/></QueryClientProvider>);
  await screen.findByRole('heading',{name:'Owner 1'});
  const headings=()=>screen.getAllByRole('heading',{level:2}).map(heading=>heading.textContent);
  expect(headings()).toEqual(['Owner 1','Admin 1','Member 2','Viewer 1']);
  fireEvent.change(screen.getByRole('combobox'),{target:{value:'member'}});
  expect(headings()).toEqual(['Member 2']);
  fireEvent.change(screen.getByRole('searchbox'),{target:{value:'member-4'}});
  expect(headings()).toEqual(['Member 1']);
  expect(screen.getByText('member-4')).toBeTruthy();
  expect(screen.queryByText('member-1')).toBeNull();
});

type SyncAnswer = () => Response | Promise<Response>;

// Renders the panel for one role and records every request, answering the sync endpoint with the given responses in turn.
function renderSync(role: PanelProps['role'], githubManaged: boolean, answers: SyncAnswer[] = [() => Response.json({ synced: true })]) {
  const user = { id: '019abc00-0000-7000-8000-000000000001', github_id: '123', username: 'owner', avatar_url: null };
  const props: PanelProps = { workspaceId, role, githubManaged, profile: { user, csrf_token: 'fixture-csrf', theme: 'system' }, onProfile: vi.fn() };
  const calls: { method: string; path: string }[] = [];
  const queue = [...answers];
  vi.stubGlobal('fetch', vi.fn(async (path: RequestInfo | URL, init?: RequestInit) => {
    const request = { method: init?.method ?? 'GET', path: String(path) };
    calls.push(request);
    if (request.path.includes('/members/sync')) return (queue.length > 1 ? queue.shift()! : queue[0])();
    return Response.json({ items: [], next_cursor: null });
  }));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = <QueryClientProvider client={client}><MembersPanel {...props}/></QueryClientProvider>;
  const result = render(view);
  return { calls, rerender: () => result.rerender(view), syncs: () => calls.filter(call => call.path.includes('/members/sync')), lists: () => calls.filter(call => call.path.endsWith('/members')) };
}

const syncPath = `/api/v1/workspaces/${workspaceId}/members/sync`;

it('synchronizes once when an owner opens the members of a GitHub-managed workspace', async () => {
  const panel = renderSync('owner', true);
  await waitFor(() => expect(panel.syncs()).toEqual([{ method: 'POST', path: `${syncPath}?if_stale=true` }]));
  await waitFor(() => expect(panel.lists().length).toBe(2)); // the list is read again after a real import
  expect(await screen.findByText('Members have been synchronized.')).toBeTruthy();
});

it('does not synchronize again when the panel renders again', async () => {
  const panel = renderSync('admin', true);
  await waitFor(() => expect(panel.syncs().length).toBe(1));
  panel.rerender();
  panel.rerender();
  await screen.findByText('Members have been synchronized.');
  expect(panel.syncs().length).toBe(1);
});

it.each([['member', true], ['viewer', true], ['owner', false], ['admin', false]] as const)('does not synchronize for a %s when managed is %s', async (role, managed) => {
  const panel = renderSync(role, managed);
  await waitFor(() => expect(panel.lists().length).toBe(1));
  expect(panel.syncs()).toEqual([]);
});

it('says nothing about a synchronization that was skipped because the roster is current', async () => {
  const panel = renderSync('owner', true, [() => Response.json({ synced: true, skipped: true })]);
  await waitFor(() => expect(panel.syncs().length).toBe(1));
  await waitFor(() => expect(screen.queryByText('Synchronizing members…')).toBeNull());
  expect(screen.queryByText('Members have been synchronized.')).toBeNull();
  expect(panel.lists().length).toBe(1);
});

it('shows progress while the import runs and never offers a Sync members button', async () => {
  let finish: (response: Response) => void = () => {};
  const pending = new Promise<Response>(resolve => { finish = resolve; });
  renderSync('owner', true, [() => pending]);
  expect(await screen.findByText('Synchronizing members…')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Sync members' })).toBeNull();
  finish(Response.json({ synced: true }));
  await screen.findByText('Members have been synchronized.');
  expect(screen.queryByRole('button', { name: 'Sync members' })).toBeNull();
  expect(screen.queryByRole('button', { name: 'Retry synchronization' })).toBeNull();
});

it('shows the failure and a retry that always synchronizes', async () => {
  const panel = renderSync('owner', true, [() => Response.json({ code: 'provider_unavailable', message: 'GitHub is unavailable' }, { status: 502 }), () => Response.json({ synced: true })]);
  expect(await screen.findByText('GitHub is unavailable')).toBeTruthy();
  fireEvent.click(await screen.findByRole('button', { name: 'Retry synchronization' }));
  await screen.findByText('Members have been synchronized.');
  expect(panel.syncs()).toEqual([{ method: 'POST', path: `${syncPath}?if_stale=true` }, { method: 'POST', path: syncPath }]);
  expect(screen.queryByRole('button', { name: 'Retry synchronization' })).toBeNull();
});

it('lets an owner invite, change roles and remove members in a GitHub-managed workspace', async () => {
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', { configurable: true, value: function(this: HTMLDialogElement) { this.setAttribute('open', ''); } });
  Object.defineProperty(HTMLDialogElement.prototype, 'close', { configurable: true, value: function(this: HTMLDialogElement) { this.removeAttribute('open'); } });
  try {
    const ownerUser = { id: '019abc00-0000-7000-8000-000000000001', github_id: '123', username: 'owner', avatar_url: null };
    const devUser = { id: '019abc00-0000-7000-8000-000000000009', github_id: '456', username: 'dev', avatar_url: null };
    const items: Member[] = [
      { workspace_id: workspaceId, role: 'owner', user: ownerUser, joined_at: '2026-12-20T00:00:00Z', has_signed_in: true },
      { workspace_id: workspaceId, role: 'member', user: devUser, joined_at: '2026-12-20T00:00:00Z', has_signed_in: true },
    ];
    const mutations: { method: string; path: string; body: string | null }[] = [];
    vi.stubGlobal('fetch', vi.fn(async (path: RequestInfo | URL, init?: RequestInit) => {
      const url = String(path);
      const method = init?.method ?? 'GET';
      if (url.includes('/members/sync')) return Response.json({ synced: true, skipped: true });
      if (method === 'PATCH' && url.endsWith(`/members/${devUser.id}`)) {
        mutations.push({ method, path: url, body: init?.body ? String(init.body) : null });
        return Response.json({ ...items[1], role: 'admin' });
      }
      if (method === 'DELETE' && url.endsWith(`/members/${devUser.id}`)) {
        mutations.push({ method, path: url, body: null });
        return new Response(null, { status: 204 });
      }
      return Response.json({ items: url.endsWith('/members') ? items : [], next_cursor: null });
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(<QueryClientProvider client={client}><MembersPanel workspaceId={workspaceId} role="owner" githubManaged profile={{ user: ownerUser, csrf_token: 'fixture-csrf', theme: 'system' }} onProfile={vi.fn()}/></QueryClientProvider>);
    expect(await screen.findByRole('button', { name: 'Invite member' })).toBeTruthy();
    expect(screen.getByRole('tab', { name: 'Invitations' })).toBeTruthy();
    const roleSelect = await screen.findByLabelText('Role of dev');
    fireEvent.change(roleSelect, { target: { value: 'admin' } });
    await waitFor(() => expect(mutations).toContainEqual({ method: 'PATCH', path: `/api/v1/workspaces/${workspaceId}/members/${devUser.id}`, body: JSON.stringify({ role: 'admin' }) }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove dev' }));
    expect(await screen.findByText(/removed as a collaborator from the connected GitHub repositories/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(mutations).toContainEqual({ method: 'DELETE', path: `/api/v1/workspaces/${workspaceId}/members/${devUser.id}`, body: null }));
  } finally {
    Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal');
    Reflect.deleteProperty(HTMLDialogElement.prototype, 'close');
  }
});
