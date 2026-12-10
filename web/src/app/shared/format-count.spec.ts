import { buildLocale, formatCount } from './format-count';

describe('formatCount', () => {
  it('R-API-015 groups a count as the reader\'s language does, in English and in German', () => {
    expect(formatCount(1_240, 'en-US')).toBe('1,240');
    expect(formatCount(1_240, 'de')).toBe('1.240');
    expect(formatCount(12_500_000, 'en-US')).toBe('12,500,000');
    expect(formatCount(12_500_000, 'de')).toBe('12.500.000');
    expect(formatCount(999, 'de')).toBe('999');
    expect(formatCount(0, 'en-US')).toBe('0');
  });

  it('R-API-015 takes the language of the build where none is given', () => {
    const built = $localize.locale;
    try {
      $localize.locale = 'de';
      expect(buildLocale()).toBe('de');
      expect(formatCount(3_000)).toBe('3.000');
      $localize.locale = undefined;
      expect(buildLocale()).toBe('en-US');
      expect(formatCount(3_000)).toBe('3,000');
    } finally {
      $localize.locale = built;
    }
  });
});
