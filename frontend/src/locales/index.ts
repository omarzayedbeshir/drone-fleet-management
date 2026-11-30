import { en } from './en';
import { ar } from './ar';
export type MessageKey = keyof typeof en;
export type Language = 'en' | 'ar';
export const LANGUAGE_STORAGE_KEY = 'aerosync.language';
const catalogues: Record<Language, Record<MessageKey, string>> = { en, ar };

function storedLanguage(): Language {
  try {
    const value = window.localStorage.getItem(LANGUAGE_STORAGE_KEY);
    if (value === 'en' || value === 'ar') return value;
  } catch {
    return 'en';
  }
  return typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('ar') ? 'ar' : 'en';
}

let current: Language = storedLanguage();

export function language(): Language { return current; }

export function dateLocale(value: Language = current): string | undefined { return value === 'ar' ? 'ar-u-nu-latn' : undefined; }

export function direction(value: Language = current): 'rtl' | 'ltr' { return value === 'ar' ? 'rtl' : 'ltr'; }

export function applyLanguage(root: HTMLElement = document.documentElement): void {
  root.lang = current;
  root.dir = direction();
}

export function setLanguage(value: Language, reload: () => void = () => window.location.reload()): void {
  if (value === current) return;
  current = value;
  try {
    window.localStorage.setItem(LANGUAGE_STORAGE_KEY, value);
  } catch {
  }
  applyLanguage();
  reload();
}

export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
  const text = catalogues[current][key] ?? en[key];
  return text.replace(/\{([a-z_]+)\}/g, (match, name: string) => Object.prototype.hasOwnProperty.call(values, name) ? String(values[name]) : match);
}
