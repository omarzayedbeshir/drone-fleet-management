import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { en } from './en';
import { ar } from './ar';

const placeholders = (text: string) => (text.match(/\{[a-z_]+\}/g) ?? []).sort();
const edges = (text: string) => [text.startsWith(' '), text.endsWith(' ')];
const latinOnly = /^[\sA-Za-z0-9.,:;!?()[\]+\-–·/&]*$/;

async function load(stored: string | null, browser = 'en-US') {
  vi.resetModules();
  window.localStorage.clear();
  if (stored !== null) window.localStorage.setItem('aerosync.language', stored);
  vi.spyOn(navigator, 'language', 'get').mockReturnValue(browser);
  return import('./index');
}

describe('Arabic catalogue', () => {
  it('has exactly the same keys as English', () => {
    expect(Object.keys(ar).sort()).toEqual(Object.keys(en).sort());
  });

  it('keeps every placeholder', () => {
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(placeholders(ar[key]), key).toEqual(placeholders(en[key]));
    }
  });

  it('keeps leading and trailing spaces used to join fragments', () => {
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(edges(ar[key]), key).toEqual(edges(en[key]));
    }
  });

  it('translates every sentence', () => {
    const untranslated = (Object.keys(en) as (keyof typeof en)[])
      .filter(key => /[a-z]{3}\s+[a-z]{3}/i.test(en[key]) && latinOnly.test(ar[key]));
    expect(untranslated).toEqual([]);
  });

  it('has no empty values', () => {
    expect(Object.values(ar).filter(value => value.length === 0)).toEqual([]);
  });
});

describe('language selection', () => {
  beforeEach(() => { document.documentElement.removeAttribute('dir'); document.documentElement.lang = 'en'; });
  afterEach(() => { vi.restoreAllMocks(); window.localStorage.clear(); });

  it('defaults to English for an English browser', async () => {
    const locales = await load(null);
    expect(locales.language()).toBe('en');
    expect(locales.t('sign_in_ada2e9e')).toBe('Sign in');
  });

  it('defaults to Arabic for an Arabic browser', async () => {
    const locales = await load(null, 'ar-EG');
    expect(locales.language()).toBe('ar');
    expect(locales.t('sign_in_ada2e9e')).toBe('تسجيل الدخول');
  });

  it('prefers the saved choice over the browser language', async () => {
    const locales = await load('en', 'ar-EG');
    expect(locales.language()).toBe('en');
  });

  it('ignores an invalid saved value', async () => {
    const locales = await load('fr');
    expect(locales.language()).toBe('en');
  });

  it('fills placeholders in Arabic', async () => {
    const locales = await load('ar');
    expect(locales.t('drone_registered', { name: 'Surveyor' })).toBe('تم تسجيل Surveyor.');
    expect(locales.t('cancel_mission_at')).toBe('إلغاء المهمة في {location}');
  });

  it('sets right-to-left direction for Arabic', async () => {
    const locales = await load('ar');
    locales.applyLanguage();
    expect(document.documentElement.dir).toBe('rtl');
    expect(document.documentElement.lang).toBe('ar');
  });

  it('sets left-to-right direction for English', async () => {
    const locales = await load('en');
    locales.applyLanguage();
    expect(document.documentElement.dir).toBe('ltr');
    expect(locales.direction('ar')).toBe('rtl');
  });

  it('saves a new language and reloads once', async () => {
    const locales = await load('en');
    const reload = vi.fn();
    locales.setLanguage('ar', reload);
    expect(window.localStorage.getItem('aerosync.language')).toBe('ar');
    expect(document.documentElement.dir).toBe('rtl');
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('does not reload when the language is unchanged', async () => {
    const locales = await load('ar');
    const reload = vi.fn();
    locales.setLanguage('ar', reload);
    expect(reload).not.toHaveBeenCalled();
  });

  it('still switches when storage is blocked', async () => {
    const locales = await load('en');
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked'); });
    const reload = vi.fn();
    locales.setLanguage('ar', reload);
    expect(locales.language()).toBe('ar');
    expect(reload).toHaveBeenCalledTimes(1);
  });
});

describe('dates follow the interface language', () => {
  afterEach(() => { vi.restoreAllMocks(); window.localStorage.clear(); });

  it('uses Arabic month names with Latin digits in Arabic', async () => {
    const locales = await load('ar');
    const text = new Intl.DateTimeFormat(locales.dateLocale(), { dateStyle: 'long', timeZone: 'UTC' }).format(new Date('2026-12-01T00:00:00Z'));
    expect(text).toContain('ديسمبر');
    expect(text).toContain('2026');
  });

  it('keeps the browser default in English', async () => {
    const locales = await load('en');
    expect(locales.dateLocale()).toBeUndefined();
  });
});
