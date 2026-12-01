import { t } from './locales';
export const AUTH_ACTIVITY_EVENT = 'aerosync:auth-activity';
export const AUTH_EXPIRED_EVENT = 'aerosync:auth-expired';

export type Role = 'system_administrator' | 'fleet_manager' | 'pilot' | 'maintenance_technician';
export interface User {
  id: string;
  organisation_id: string | null;
  name: string;
  email: string;
  role: Role;
}

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'DELETE' | 'PUT';
  body?: unknown;
  signal?: AbortSignal;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  let response: Response;
  try {
    const timeout = AbortSignal.timeout(10000);
    response = await fetch(`/api/v1${path}`, {
      method: options.method ?? 'GET',
      credentials: 'same-origin',
      headers: options.body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal ? AbortSignal.any([options.signal, timeout]) : timeout,
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new ApiError(0, t("unable_to_reach_aerosync_check_your_connecti_2c1d4b9"));
  }
  if (response.status === 401 && path !== '/auth/login' && path !== '/auth/me') {
    window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT));
  }
  if (path !== '/auth/login' && path !== '/auth/logout' && response.status !== 401 && response.status < 500) {
    window.dispatchEvent(new Event(AUTH_ACTIVITY_EVENT));
  }
  if (!response.ok) {
    const data = await response.json().catch(() => null) as { error?: string } | null;
    throw new ApiError(response.status, data?.error ?? t("something_went_wrong_please_try_again_9a3ea05"));
  }
  if (response.status === 204) return undefined as T;
  return await response.json() as T;
}

// Retain the small authentication helper while sharing transport/session handling.
export function request<T>(path: string, body?: unknown): Promise<T> {
  return apiRequest<T>(`/auth/${path}`, { method: body === undefined ? 'GET' : 'POST', body });
}

export async function downloadReport(kind: string, format: 'csv' | 'pdf'): Promise<void> {
  const response = await fetch(`/api/v1/reports/${encodeURIComponent(kind)}/${format}`, { credentials: 'same-origin', signal: AbortSignal.timeout(10000) });
  if (response.status === 401) window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT));
  if (response.status !== 401 && response.status < 500) window.dispatchEvent(new Event(AUTH_ACTIVITY_EVENT));
  if (!response.ok) {
    const data = await response.json().catch(() => null) as {error?:string}|null;
    throw new ApiError(response.status, data?.error ?? t("unable_to_download_report_a9de6dd"));
  }
  const url = URL.createObjectURL(await response.blob());
  const anchor = document.createElement('a'); anchor.href=url; anchor.download=`aerosync-${kind}.${format}`;document.body.appendChild(anchor);anchor.click();anchor.remove();window.setTimeout(()=>URL.revokeObjectURL(url),1000);
}
