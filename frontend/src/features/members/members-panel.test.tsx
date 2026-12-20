// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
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
