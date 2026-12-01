import { t, dateLocale, language } from './locales';
import { useEffect, useState, type FormEvent } from 'react';
import { statusLabels, type DroneStatus } from './drones';
import { apiRequest, type User } from './api';

interface Aircraft { id: string; name: string }
interface Alert { code: string; status: string; escalation_level: number; id: string; message: string; severity: string; resolved_at: string | null; created_at: string }
interface Issue { id: string; description: string; severity: string; resolved_at: string | null; created_at: string }
interface Service { id: string; summary: string; created_at: string; flight_time_seconds: number; released_grounding: boolean; cost_minor?: number | null; cost_currency?: string | null }
interface Retirement { id: string; battery_serial: string; reason: string; retired_at: string; cycles_at_retirement: number }
interface Overview {
 status: string; flight_time_seconds: number; battery_cycles: number; due_seconds: number | null;
 battery_rated_cycles: number | null; battery_alert_fraction: number;
 alerts: Alert[]; issues: Issue[]; services: Service[]; retirements?: Retirement[];
}
interface Notification extends Alert { drone_id: string; read_at: string | null }
const message = (error: unknown) => error instanceof Error ? error.message : t('team_ui_00');
const date = (value: string) => new Date(value).toLocaleString(dateLocale());

function severity(value: string, title = false) {
 if (value === 'warning') return t(title ? 'maint_warning_title' : 'maint_warning');
 if (value === 'critical') return t(title ? 'maint_critical_title' : 'maint_critical');
 if (value === 'emergency') return t(title ? 'maint_emergency_title' : 'maint_emergency');
 return value;
}
export function Maintenance({ user }: { user: User }) {
 const [drones, setDrones] = useState<Aircraft[]>([]);
 const [droneID, setDroneID] = useState('');
 const [data, setData] = useState<Overview | null>(null);
 const [notifications, setNotifications] = useState<Notification[]>([]);
 const [offset, setOffset] = useState(0);
 const [inboxOffset, setInboxOffset] = useState(0);
 const [refresh, setRefresh] = useState(0);
 const [error, setError] = useState('');
 const [notice, setNotice] = useState('');
 const [loading, setLoading] = useState(true);
 const [busy, setBusy] = useState(false);
 const canService = user.role === 'fleet_manager' || user.role === 'maintenance_technician';
 useEffect(() => {
  const controller = new AbortController();
  async function loadDrones() {
   const all: Aircraft[] = [];
   let more = true;
   for (let start = 0; more; start += 100) {
    const result = await apiRequest<{ drones: Aircraft[]; pagination: { has_more: boolean } }>(`/drones?limit=100&offset=${start}`, { signal: controller.signal });
    all.push(...result.drones); more = result.pagination.has_more;
   }
   if (!controller.signal.aborted) setDrones(all);
  }
  loadDrones().catch(e => { if (!controller.signal.aborted) setError(message(e)); });
  return () => controller.abort();
 }, []);
 useEffect(() => {
  const controller = new AbortController();
  setLoading(true); setError(''); setData(null);
  Promise.all([
   apiRequest<{ notifications: Notification[] }>(`/maintenance/notifications?offset=${inboxOffset}`, { signal: controller.signal }),
   droneID ? apiRequest<Overview>(`/drones/${droneID}/maintenance?offset=${offset}`, { signal: controller.signal }) : Promise.resolve(null),
  ]).then(([inbox, overview]) => {
   if (!controller.signal.aborted) { setNotifications(inbox.notifications); setData(overview); }
  }).catch(e => { if (!controller.signal.aborted) { setNotifications([]); setError(message(e)); } })
   .finally(() => { if (!controller.signal.aborted) setLoading(false); });
  return () => controller.abort();
 }, [droneID, offset, inboxOffset, refresh]);
 async function change(path: string, method: 'POST' | 'PUT', body: unknown, success: string, form?: HTMLFormElement) {
  if (busy) return;
  setBusy(true); setError(''); setNotice('');
  try {
   await apiRequest(path, { method, body }); form?.reset(); setNotice(success); setRefresh(v => v + 1);
  } catch (e) { setError(message(e)); } finally { setBusy(false); }
 }
 function report(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const form = event.currentTarget; const values = new FormData(form);
  void change(`/drones/${droneID}/maintenance/issues`, 'POST', { description: values.get('description'), severity: values.get('severity') }, t('team_ui_01'), form);
 }
 function service(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const form = event.currentTarget; const values = new FormData(form);
  const cost = String(values.get('cost_minor') ?? ''); const currency = String(values.get('cost_currency') ?? '').trim().toUpperCase();
  if ((cost !== '') !== (currency !== '')) { setError(t('maint_cost_pair')); return; }
  void change(`/drones/${droneID}/maintenance/services`, 'POST', { ...(cost !== '' ? {cost_minor: Number(cost), cost_currency: currency} : {}), summary: values.get('summary'), resolve_issue_ids: values.getAll('issue_id'), release_grounding: values.has('release') }, t('team_ui_02'), form);
 }
 function retire(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const form = event.currentTarget; const values = new FormData(form);
  void change(`/drones/${droneID}/battery-retirements`, 'POST', { battery_serial: values.get('battery_serial'), reason: values.get('reason') }, t('maint_retired'), form);
 }
 function threshold(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const value = String(new FormData(event.currentTarget).get('hours'));
  void change(`/drones/${droneID}/maintenance/threshold`, 'PUT', { due_seconds: value ? Math.round(Number(value) * 3600) : null }, t('team_ui_03'));
 }
 function rating(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const values = new FormData(event.currentTarget); const cycles = String(values.get('rated'));
  void change(`/drones/${droneID}/battery-rating`, 'PUT', { rated_cycles: cycles ? Number(cycles) : null, alert_fraction: Number(values.get('fraction')) / 100 }, t('team_ui_04'));
 }
 return <section className="registry maintenance" aria-labelledby="maintenance-title">
  <div className="workspace-heading"><div><h3 id="maintenance-title">{t('team_ui_05')}</h3><p>{t('team_ui_06')}</p></div>
   <button className="secondary" disabled={busy || loading} onClick={() => setRefresh(v => v + 1)}>{t('team_ui_07')}</button></div>
  {error && <p role="alert" className="error">{error}</p>}{notice && <p role="status">{notice}</p>}
  <section className="panel" aria-labelledby="inbox-title"><h4 id="inbox-title">{t('team_ui_08')}</h4>
   {!loading && notifications.length === 0 && <p>{t('team_ui_09')}</p>}
   <ul className="maintenance-list">{notifications.map(n => <li key={n.id}><strong>{severity(n.severity, true)}</strong> · {n.message}<span>{date(n.created_at)}</span>
    {n.read_at ? <span>{t('team_ui_10')}</span> : <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/notifications/${n.id}/read`, 'POST', {}, t('team_ui_11'))}>{t('team_ui_12')}</button>}
    <button className="text-button" disabled={busy} onClick={() => { setDroneID(n.drone_id); setOffset(0); }}>{t('team_ui_13')}</button></li>)}</ul>
   <nav aria-label={t('team_ui_14')} className="row-actions"><button className="secondary" disabled={inboxOffset === 0 || busy || loading} onClick={() => setInboxOffset(v => v - 100)}>{t('team_ui_15')}</button><button className="secondary" disabled={notifications.length < 100 || busy || loading} onClick={() => setInboxOffset(v => v + 100)}>{t('team_ui_16')}</button></nav>
  </section>
  <label>{t('team_ui_17')}<select value={droneID} disabled={busy} onChange={e => { setDroneID(e.target.value); setOffset(0); setNotice(''); }}><option value="">{t('team_ui_18')}</option>{drones.map(d => <option key={d.id} value={d.id}>{d.name}</option>)}</select></label>
  {loading && <p role="status">{t('team_ui_19')}</p>}
  {data && !loading && <div key={`${droneID}-${refresh}`}>
   <p><strong>{data.status === 'grounded' ? t('team_ui_20') : t('maint_current', {status: language() === 'ar' ? statusLabels[data.status as DroneStatus] ?? data.status : data.status})}</strong> · {(data.flight_time_seconds / 3600).toFixed(1)}{t('maint_flight_hours')}{data.battery_cycles}{t('maint_cycles')}</p>
   <section className="panel"><h4>{t('team_ui_21')}</h4><p>{t('team_ui_22')}</p><ul className="maintenance-list">{data.alerts.map(a => <li key={a.id}><strong>{severity(a.severity)}</strong> · {a.message}<span>{a.resolved_at ? t('maint_resolved_at', {date: date(a.resolved_at)}) : a.status === 'acknowledged' ? t('team_ui_23') : t('team_ui_24')}{t('maint_escalation', {level: a.escalation_level ?? 0})}</span>
    {canService && !a.resolved_at && a.status !== 'acknowledged' && <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/alerts/${a.id}/acknowledge`, 'POST', {}, t('team_ui_25'))}>{t('team_ui_26')}</button>}
    {canService && !a.resolved_at && a.code?.startsWith('manual:') && <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/alerts/${a.id}/resolve`, 'POST', {}, t('team_ui_27'))}>{t('team_ui_28')}</button>}</li>)}</ul>{!data.alerts.length && <p>{t('team_ui_29')}</p>}</section>
   <form className="panel" onSubmit={report}><h4>{t('team_ui_30')}</h4><fieldset disabled={busy}><label>{t('team_ui_31')}<textarea name="description" required minLength={5} maxLength={2000} rows={3} /></label><label>{t('team_ui_32')}<select name="severity" defaultValue="warning"><option value="warning">{t('team_ui_33')}</option><option value="critical">{t('team_ui_34')}</option></select></label><button type="submit">{t('team_ui_35')}</button></fieldset></form>
   {canService && <>
    <form className="panel" onSubmit={threshold}><h4>{t('team_ui_36')}</h4><p>{t('team_ui_37')}</p><fieldset disabled={busy}><label>{t('team_ui_38')}<input name="hours" type="number" min="0.01" step="0.01" max="1000000000" defaultValue={data.due_seconds === null ? '' : data.due_seconds / 3600} /></label><button type="submit">{t('team_ui_39')}</button></fieldset></form>
    {user.role === 'fleet_manager' && <form className="panel" onSubmit={rating}><h4>{t('team_ui_40')}</h4><fieldset disabled={busy}><label>{t('team_ui_41')}<input name="rated" type="number" min="1" max="1000000000" step="1" defaultValue={data.battery_rated_cycles ?? ''} /></label><label>{t('team_ui_42')}<input name="fraction" type="number" min="0.01" max="100" step="0.01" required defaultValue={data.battery_alert_fraction * 100} /></label><button type="submit">{t('team_ui_43')}</button></fieldset></form>}
    <form className="panel" onSubmit={service}><h4>{t('team_ui_44')}</h4><fieldset disabled={busy}><label>{t('team_ui_45')}<textarea name="summary" required minLength={5} maxLength={2000} rows={3} /></label>
     <label>{t('maint_cost')}<input name="cost_minor" type="number" min="0" max="1000000000000" step="1" /></label><label>{t('maint_currency')}<input name="cost_currency" pattern="[A-Za-z]{3}" maxLength={3} placeholder="EGP" /></label><p>{t('team_ui_46')}</p>{data.issues.filter(i => !i.resolved_at).map(i => <label className="mission-checkbox" key={i.id}><input name="issue_id" type="checkbox" value={i.id} />{i.description}</label>)}
     <label className="mission-checkbox"><input name="release" type="checkbox" />{t('team_ui_47')}</label><p>{t('team_ui_48')}</p><button type="submit">{t('team_ui_49')}</button></fieldset></form>
    <form className="panel" onSubmit={retire}><h4>{t('maint_retire')}</h4><fieldset disabled={busy}><label>{t('maint_serial')}<input name="battery_serial" required maxLength={200} /></label><label>{t('maint_reason')}<textarea name="reason" required minLength={5} maxLength={1000} /></label><button type="submit">{t('maint_retire_button')}</button></fieldset></form>
   </>}
   {canService && <section className="panel"><h4>{t('report_retirements')}</h4><ul className="maintenance-list">{(data.retirements ?? []).map(b => <li key={b.id}>{b.battery_serial} · {b.reason}<span>{date(b.retired_at)} · {b.cycles_at_retirement}</span></li>)}</ul>{!data.retirements?.length && <p>{t('maint_no_retirements')}</p>}</section>}
   <section className="panel"><h4>{t('team_ui_50')}</h4><ul className="maintenance-list">{data.issues.map(i => <li key={i.id}>{i.description}<span>{severity(i.severity)} · {i.resolved_at ? t('team_ui_51') : t('team_ui_24')} · {date(i.created_at)}</span></li>)}</ul>{!data.issues.length && <p>{t('team_ui_52')}</p>}</section>
   {canService && <section className="panel"><h4>{t('team_ui_53')}</h4><ul className="maintenance-list">{data.services.map(s => <li key={s.id}>{s.summary}<span>{date(s.created_at)} · {(s.flight_time_seconds / 3600).toFixed(1)}{t('maint_hours')}{s.released_grounding ? t('maint_grounding_released') : ''}{s.cost_minor != null && ` · ${s.cost_minor} ${s.cost_currency} (${t('maint_minor_units')})`}</span></li>)}</ul>{!data.services.length && <p>{t('team_ui_54')}</p>}</section>}
   <nav aria-label={t('team_ui_55')} className="row-actions"><button className="secondary" disabled={offset === 0 || busy} onClick={() => setOffset(v => v - 100)}>{t('team_ui_56')}</button><button className="secondary" disabled={busy || Math.max(data.alerts.length, data.issues.length, data.services.length, data.retirements?.length ?? 0) < 100} onClick={() => setOffset(v => v + 100)}>{t('team_ui_57')}</button></nav>
  </div>}
 </section>;
}
