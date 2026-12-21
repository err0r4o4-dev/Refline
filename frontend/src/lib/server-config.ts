export interface ServerConfig {
  apiOrigin: string;
  appOrigin: string;
  loginProxyKey?: string;
}

function origin(value: string | undefined): string | undefined {
  if (!value) return undefined;
  try {
    const url = new URL(value);
    if ((url.protocol !== 'http:' && url.protocol !== 'https:') || url.username || url.password || url.pathname !== '/' || url.search || url.hash) {
      return undefined;
    }
    return url.origin;
  } catch {
    return undefined;
  }
}

export function readServerConfig(env: Record<string, string | undefined>): ServerConfig {
  const apiOrigin = origin(env.API_INTERNAL_URL);
  const appOrigin = origin(env.APP_ORIGIN);
  const secure = appOrigin?.startsWith('https://');
  const mode = env.REFLINE_DEPLOYMENT_MODE || (env.VERCEL !== '1' && !secure ? 'local' : '');
  const hosted = mode === 'vercel';
  const loginProxyKey = env.LOGIN_PROXY_HMAC_KEY;
  const invalid = [
    (!apiOrigin || (hosted && !apiOrigin.startsWith('https://'))) && 'API_INTERNAL_URL',
    (!appOrigin || (hosted && !appOrigin.startsWith('https://'))) && 'APP_ORIGIN',
    (!['local','self-hosted','vercel'].includes(mode) || (env.VERCEL === '1' && !hosted) || (mode === 'local' && secure)) && 'REFLINE_DEPLOYMENT_MODE',
    (hosted && env.VERCEL !== '1') && 'VERCEL',
    (hosted && !/^[a-fA-F0-9]{64}$/.test(loginProxyKey ?? '')) && 'LOGIN_PROXY_HMAC_KEY',
    (!hosted && !!loginProxyKey) && 'VERCEL',
  ].filter(Boolean);
  if (!apiOrigin || !appOrigin || invalid.length > 0) {
    throw new Error(`Missing or invalid configuration: ${invalid.join(', ')}`);
  }
  return hosted ? { apiOrigin, appOrigin, loginProxyKey } : { apiOrigin, appOrigin };
}
