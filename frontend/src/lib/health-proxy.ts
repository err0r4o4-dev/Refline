const headers = { 'Cache-Control': 'no-store' };

export function unavailableHealth(): Response {
  return Response.json({ status: 'unavailable' }, { status: 503, headers });
}

export async function forwardHealth(
  check: string,
  apiOrigin: string,
  fetcher: typeof fetch = fetch,
  requestSignal?: AbortSignal,
): Promise<Response> {
  if (check !== 'live' && check !== 'ready') {
    return Response.json({ code: 'not_found', message: 'Resource not found', request_id: crypto.randomUUID() }, { status: 404, headers });
  }

  const timeout = AbortSignal.timeout(3000);
  const signal = requestSignal ? AbortSignal.any([requestSignal, timeout]) : timeout;
  try {
    const upstream = await fetcher(new URL(`/api/v1/health/${check}`, apiOrigin), {
      method: 'GET',
      cache: 'no-store',
      redirect: 'error',
      signal,
    });
    const expectedStatus = upstream.status === 200 ? 'ok' : upstream.status === 503 ? 'unavailable' : undefined;
    if (!expectedStatus || !upstream.headers.get('content-type')?.includes('application/json')) {
      return unavailableHealth();
    }
    const body: unknown = await upstream.json();
    if (typeof body !== 'object' || body === null || !('status' in body) || body.status !== expectedStatus || Object.keys(body).length !== 1) {
      return unavailableHealth();
    }
    return Response.json({ status: expectedStatus }, { status: upstream.status, headers });
  } catch {
    return unavailableHealth();
  }
}
