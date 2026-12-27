import { describe, expect, it } from 'vitest';
import { readServerConfig } from './server-config';

describe('readServerConfig', () => {
  it('accepts canonical local service origins', () => {
    expect(readServerConfig({ API_INTERNAL_URL: 'http://api:8080', APP_ORIGIN: 'http://localhost:3100' })).toEqual({
      apiOrigin: 'http://api:8080', appOrigin: 'http://localhost:3100',
    });
  });

  it('reports missing variable names', () => {
    expect(() => readServerConfig({})).toThrow(/API_INTERNAL_URL.*APP_ORIGIN/);
  });

  it('requires a server-only HMAC key in hosted environments', () => {
    const env = { API_INTERNAL_URL: 'https://api.example.com', APP_ORIGIN: 'https://refline.example.com', VERCEL: '1', REFLINE_DEPLOYMENT_MODE: 'vercel' };
    expect(() => readServerConfig(env)).toThrow('LOGIN_PROXY_HMAC_KEY');
    expect(readServerConfig({...env, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)}).loginProxyKey).toBe('01'.repeat(32));
    expect(() => readServerConfig({...env, VERCEL: undefined, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)})).toThrow('VERCEL');
    expect(() => readServerConfig({...env, VERCEL: undefined, REFLINE_DEPLOYMENT_MODE: undefined})).toThrow('REFLINE_DEPLOYMENT_MODE');
    expect(readServerConfig({...env, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)}).loginAddressHeader).toBe('x-vercel-forwarded-for');
  });

  it('requires the key for self-hosted HTTPS and selects the Cloudflare address header', () => {
    const vm = { API_INTERNAL_URL: 'http://api:8080', APP_ORIGIN: 'https://refline.example.com', REFLINE_DEPLOYMENT_MODE: 'self-hosted' };
    expect(() => readServerConfig(vm)).toThrow('LOGIN_PROXY_HMAC_KEY');
    expect(() => readServerConfig({...vm, LOGIN_PROXY_HMAC_KEY: 'short'})).toThrow('LOGIN_PROXY_HMAC_KEY');
    expect(readServerConfig({...vm, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)})).toEqual({
      apiOrigin: 'http://api:8080', appOrigin: 'https://refline.example.com', loginProxyKey: '01'.repeat(32), loginAddressHeader: 'cf-connecting-ip',
    });
    expect(() => readServerConfig({...vm, VERCEL: '1', LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)})).toThrow('REFLINE_DEPLOYMENT_MODE');
  });

  it('keeps the key optional for self-hosted HTTP and refuses it in local mode', () => {
    const http = { API_INTERNAL_URL: 'http://api:8080', APP_ORIGIN: 'http://localhost:3100', REFLINE_DEPLOYMENT_MODE: 'self-hosted' };
    expect(readServerConfig(http)).toEqual({ apiOrigin: 'http://api:8080', appOrigin: 'http://localhost:3100' });
    expect(readServerConfig({...http, LOGIN_PROXY_HMAC_KEY: ''}).loginAddressHeader).toBeUndefined();
    expect(readServerConfig({...http, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)}).loginAddressHeader).toBe('cf-connecting-ip');
    expect(() => readServerConfig({...http, LOGIN_PROXY_HMAC_KEY: 'short'})).toThrow('LOGIN_PROXY_HMAC_KEY');
    expect(() => readServerConfig({...http, REFLINE_DEPLOYMENT_MODE: 'local', LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)})).toThrow('LOGIN_PROXY_HMAC_KEY');
  });

  it('rejects credentials or non-origin paths without leaking configuration values', () => {
    expect(() => readServerConfig({ API_INTERNAL_URL: 'http://api:8080/path', APP_ORIGIN: 'http://localhost:3100' })).toThrow('API_INTERNAL_URL');
    const invalid = () => readServerConfig({ API_INTERNAL_URL: 'invalid-origin-value', APP_ORIGIN: 'http://localhost:3100' });
    expect(invalid).toThrow('API_INTERNAL_URL');
    expect(invalid).not.toThrow('invalid-origin-value');
  });
});
