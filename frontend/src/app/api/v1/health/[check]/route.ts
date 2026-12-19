import { forwardHealth, unavailableHealth } from '@/lib/health-proxy';
import { readServerConfig } from '@/lib/server-config';

export const runtime = 'nodejs';

export async function GET(request: Request, context: { params: Promise<{ check: string }> }): Promise<Response> {
  const { check } = await context.params;
  try {
    const { apiOrigin } = readServerConfig(process.env);
    return await forwardHealth(check, apiOrigin, fetch, request.signal);
  } catch {
    return unavailableHealth();
  }
}
