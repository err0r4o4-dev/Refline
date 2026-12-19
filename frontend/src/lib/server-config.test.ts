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

  it('rejects credentials or non-origin paths without leaking configuration values', () => {
    expect(() => readServerConfig({ API_INTERNAL_URL: 'http://api:8080/path', APP_ORIGIN: 'http://localhost:3100' })).toThrow('API_INTERNAL_URL');
    const invalid = () => readServerConfig({ API_INTERNAL_URL: 'invalid-origin-value', APP_ORIGIN: 'http://localhost:3100' });
    expect(invalid).toThrow('API_INTERNAL_URL');
    expect(invalid).not.toThrow('invalid-origin-value');
  });
});
