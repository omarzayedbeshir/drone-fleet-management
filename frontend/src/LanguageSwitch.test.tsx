import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';

afterEach(() => { vi.restoreAllMocks(); window.localStorage.clear(); vi.resetModules(); });

async function app(stored: string) {
  vi.resetModules();
  window.localStorage.setItem('aerosync.language', stored);
  const locales = await import('./locales');
  const reload = vi.fn();
  const original = locales.setLanguage;
  vi.spyOn(locales, 'setLanguage').mockImplementation(value => original(value, reload));
  const { LanguageSwitch } = await import('./App');
  return { LanguageSwitch, reload };
}

it('offers Arabic while the interface is in English', async () => {
  const { LanguageSwitch, reload } = await app('en');
  render(<LanguageSwitch />);
  const button = screen.getByRole('button', { name: 'العربية' });
  expect(button).toHaveAttribute('lang', 'ar');
  await userEvent.click(button);
  expect(window.localStorage.getItem('aerosync.language')).toBe('ar');
  expect(document.documentElement.dir).toBe('rtl');
  expect(reload).toHaveBeenCalledTimes(1);
});

it('offers English while the interface is in Arabic', async () => {
  const { LanguageSwitch, reload } = await app('ar');
  render(<LanguageSwitch />);
  await userEvent.click(screen.getByRole('button', { name: 'English' }));
  expect(window.localStorage.getItem('aerosync.language')).toBe('en');
  expect(document.documentElement.dir).toBe('ltr');
  expect(reload).toHaveBeenCalledTimes(1);
});

it('shows the sign-in page in Arabic', async () => {
  vi.resetModules();
  window.localStorage.setItem('aerosync.language', 'ar');
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"error":"unauthenticated"}', { status: 401 })));
  const { App } = await import('./App');
  render(<App />);
  expect(await screen.findByRole('heading', { name: 'سجّل الدخول إلى مساحة عملك' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'تسجيل الدخول' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'English' })).toBeInTheDocument();
});
