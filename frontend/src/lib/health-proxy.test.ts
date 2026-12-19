import { describe, expect, it, vi } from 'vitest';
import { forwardHealth } from './health-proxy';

describe('forwardHealth', () => {
  const origin = 'http://api:8080';

  it('forwards only the allowlisted health path with a bounded request', async () => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ status: 'ok' }));
    const response = await forwardHealth('live', origin, fetcher);
    expect(fetcher).toHaveBeenCalledOnce();
    const [url, options] = fetcher.mock.calls[0];
    expect(String(url)).toBe(`${origin}/api/v1/health/live`);
    expect(options).toMatchObject({ method: 'GET', cache: 'no-store', redirect: 'error' });
    expect(options?.signal).toBeInstanceOf(AbortSignal);
    expect(response.status).toBe(200);
    expect(response.headers.get('cache-control')).toBe('no-store');
    expect(await response.json()).toEqual({ status: 'ok' });
  });

  it('preserves a database-unavailable response', async () => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ status: 'unavailable' }, { status: 503 }));
    const response = await forwardHealth('ready', origin, fetcher);
    expect(response.status).toBe(503);
    expect(await response.json()).toEqual({ status: 'unavailable' });
  });

  it('rejects arbitrary paths without a fetch', async () => {
    const fetcher = vi.fn<typeof fetch>();
    const response = await forwardHealth('../private', origin, fetcher);
    expect(fetcher).not.toHaveBeenCalled();
    expect(response.status).toBe(404);
    expect(await response.json()).toMatchObject({ code: 'not_found' });
  });

  it('maps an upstream failure to a safe health response', async () => {
    const fetcher = vi.fn<typeof fetch>().mockRejectedValue(new Error('private upstream detail'));
    const response = await forwardHealth('ready', origin, fetcher);
    expect(response.status).toBe(503);
    expect(await response.json()).toEqual({ status: 'unavailable' });
  });

  it('does not expose unexpected upstream payloads', async () => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ status: 'ok', detail: 'private upstream detail' }));
    const response = await forwardHealth('live', origin, fetcher);
    expect(response.status).toBe(503);
    expect(await response.json()).toEqual({ status: 'unavailable' });
  });
});
