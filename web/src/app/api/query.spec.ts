import { encodePath, repositoryUrl } from './refs';
import { DotSegmentError, seg } from './query';

describe('seg', () => {
  it('R-API-002 escapes every byte but the unreserved characters, so a name reads back as written', () => {
    expect(seg("a+b!'()*~")).toBe('a%2Bb%21%27%28%29%2A~');
    expect(seg('alice@example.com')).toBe('alice%40example.com');
    expect(seg('user:alice')).toBe('user%3Aalice');
    expect(seg('@acme/sdk')).toBe('%40acme%2Fsdk');
    expect(seg('ä b')).toBe('%C3%A4%20b');
    expect(seg('...')).toBe('...');
    expect(seg('.npmrc')).toBe('.npmrc');
  });

  it('R-API-002 refuses a dot segment, which the browser resolves even when it is escaped', () => {
    // The reason: the URL parser of every browser takes %2E and %2e for a dot, so no escape keeps the segment.
    expect(new URL('/api/v1/projects/%2E%2E/repositories/x', 'https://quader.test').pathname).toBe('/api/v1/repositories/x');
    expect(new URL('/api/v1/projects/a/%2e/x', 'https://quader.test').pathname).toBe('/api/v1/projects/a/x');
    for (const value of ['.', '..']) {
      expect(() => seg(value)).toThrow(DotSegmentError);
    }
    expect(() => repositoryUrl('../web')).toThrow(DotSegmentError);
    expect(() => encodePath('docs/../secret.txt')).toThrow(DotSegmentError);
    expect(encodePath('docs/a b/.hidden')).toBe('docs/a%20b/.hidden');
  });
});
