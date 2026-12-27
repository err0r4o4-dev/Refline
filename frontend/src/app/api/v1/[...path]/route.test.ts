import { afterEach, expect, it, vi } from 'vitest';
import { GET } from './route';

afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });

it('trusts only the Cloudflare address in self-hosted mode', async () => {
  vi.stubEnv('VERCEL', '');
  vi.stubEnv('REFLINE_DEPLOYMENT_MODE', 'self-hosted');
  vi.stubEnv('APP_ORIGIN', 'https://refline.example.com');
  vi.stubEnv('API_INTERNAL_URL', 'http://api:8080');
  vi.stubEnv('LOGIN_PROXY_HMAC_KEY', '01'.repeat(32));
  const fetcher = vi.fn<typeof fetch>().mockImplementation(async () => new Response(null, { status: 302, headers: { location: 'https://github.com/login/oauth/authorize?state=fixture' } }));
  vi.stubGlobal('fetch', fetcher);
  const start = async (header: string) => (await GET(new Request('https://refline.example.com/api/v1/auth/github', { headers: { [header]: '203.0.113.10' } }), { params: Promise.resolve({ path: ['auth', 'github'] }) })).headers.get('location');
  expect(await start('x-vercel-forwarded-for')).toBe('/login?error=oauth_failed');
  expect(fetcher).not.toHaveBeenCalled();
  expect(await start('cf-connecting-ip')).toContain('https://github.com/');
});
