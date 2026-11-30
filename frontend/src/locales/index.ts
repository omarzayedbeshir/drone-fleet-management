import { en } from './en';
export type MessageKey = keyof typeof en;
// Use whole-message placeholders so translators can reorder words.
export function t(key: MessageKey, values: Record<string, string | number> = {}): string { return en[key].replace(/\{([a-z_]+)\}/g, (match, name: string) => Object.prototype.hasOwnProperty.call(values, name) ? String(values[name]) : match); }
