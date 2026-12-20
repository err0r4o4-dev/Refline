export interface ServerConfig {
  apiOrigin: string;
  appOrigin: string;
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
  const invalid = [!apiOrigin && 'API_INTERNAL_URL', !appOrigin && 'APP_ORIGIN'].filter(Boolean);
  if (!apiOrigin || !appOrigin) {
    throw new Error(`Missing or invalid configuration: ${invalid.join(', ')}`);
  }
  return { apiOrigin, appOrigin };
}
