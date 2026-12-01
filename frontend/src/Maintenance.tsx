import { useEffect, useState, type FormEvent } from 'react';
import { apiRequest, type User } from './api';

interface Aircraft { id: string; name: string }
interface Alert { code: string; status: string; escalation_level: number; id: string; message: string; severity: string; resolved_at: string | null; created_at: string }
interface Issue { id: string; description: string; severity: string; resolved_at: string | null; created_at: string }
interface Service { id: string; summary: string; created_at: string; flight_time_seconds: number; released_grounding: boolean }
interface Overview {
 status: string; flight_time_seconds: number; battery_cycles: number; due_seconds: number | null;
 battery_rated_cycles: number | null; battery_alert_fraction: number;
 alerts: Alert[]; issues: Issue[]; services: Service[];
}
interface Notification extends Alert { drone_id: string; read_at: string | null }
const message = (error: unknown) => error instanceof Error ? error.message : 'Please try again.';
const date = (value: string) => new Date(value).toLocaleString();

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
  void change(`/drones/${droneID}/maintenance/issues`, 'POST', { description: values.get('description'), severity: values.get('severity') }, 'Issue reported.', form);
 }
 function service(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const form = event.currentTarget; const values = new FormData(form);
  void change(`/drones/${droneID}/maintenance/services`, 'POST', { summary: values.get('summary'), resolve_issue_ids: values.getAll('issue_id'), release_grounding: values.has('release') }, 'Service recorded.', form);
 }
 function threshold(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const value = String(new FormData(event.currentTarget).get('hours'));
  void change(`/drones/${droneID}/maintenance/threshold`, 'PUT', { due_seconds: value ? Math.round(Number(value) * 3600) : null }, 'Service threshold updated.');
 }
 function rating(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); const values = new FormData(event.currentTarget); const cycles = String(values.get('rated'));
  void change(`/drones/${droneID}/battery-rating`, 'PUT', { rated_cycles: cycles ? Number(cycles) : null, alert_fraction: Number(values.get('fraction')) / 100 }, 'Battery rating updated.');
 }
 return <section className="registry maintenance" aria-labelledby="maintenance-title">
  <div className="workspace-heading"><div><h3 id="maintenance-title">Maintenance and alerts</h3><p>Review aircraft condition, report issues, and record completed service.</p></div>
   <button className="secondary" disabled={busy || loading} onClick={() => setRefresh(v => v + 1)}>Refresh maintenance</button></div>
  {error && <p role="alert" className="error">{error}</p>}{notice && <p role="status">{notice}</p>}
  <section className="panel" aria-labelledby="inbox-title"><h4 id="inbox-title">Your notifications</h4>
   {!loading && notifications.length === 0 && <p>No notifications on this page.</p>}
   <ul className="maintenance-list">{notifications.map(n => <li key={n.id}><strong>{n.severity.charAt(0).toUpperCase() + n.severity.slice(1)}</strong> · {n.message}<span>{date(n.created_at)}</span>
    {n.read_at ? <span>Read</span> : <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/notifications/${n.id}/read`, 'POST', {}, 'Notification marked as read.')}>Mark as read</button>}
    <button className="text-button" disabled={busy} onClick={() => { setDroneID(n.drone_id); setOffset(0); }}>View aircraft</button></li>)}</ul>
   <nav aria-label="Notification pages" className="row-actions"><button className="secondary" disabled={inboxOffset === 0 || busy || loading} onClick={() => setInboxOffset(v => v - 100)}>Previous notifications</button><button className="secondary" disabled={notifications.length < 100 || busy || loading} onClick={() => setInboxOffset(v => v + 100)}>Older notifications</button></nav>
  </section>
  <label>Aircraft for maintenance<select value={droneID} disabled={busy} onChange={e => { setDroneID(e.target.value); setOffset(0); setNotice(''); }}><option value="">Select an aircraft</option>{drones.map(d => <option key={d.id} value={d.id}>{d.name}</option>)}</select></label>
  {loading && <p role="status">Loading maintenance…</p>}
  {data && !loading && <div key={`${droneID}-${refresh}`}>
   <p><strong>{data.status === 'grounded' ? 'Grounded — new mission assignments are blocked.' : `Current status: ${data.status}`}</strong> · {(data.flight_time_seconds / 3600).toFixed(1)} flight hours · {data.battery_cycles} battery cycles</p>
   <section className="panel"><h4>Condition alerts</h4><p>Acknowledgement stops escalation; it does not mark notifications as read or release grounding.</p><ul className="maintenance-list">{data.alerts.map(a => <li key={a.id}><strong>{a.severity}</strong> · {a.message}<span>{a.resolved_at ? `Resolved ${date(a.resolved_at)}` : a.status === 'acknowledged' ? 'Acknowledged' : 'Open'} · Escalation {a.escalation_level ?? 0}</span>
    {canService && !a.resolved_at && a.status !== 'acknowledged' && <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/alerts/${a.id}/acknowledge`, 'POST', {}, 'Alert acknowledged. Grounding remains in place.')}>Acknowledge alert</button>}
    {canService && !a.resolved_at && a.code?.startsWith('manual:') && <button className="text-button" disabled={busy} onClick={() => void change(`/maintenance/alerts/${a.id}/resolve`, 'POST', {}, 'Alert resolved. Record inspected service before releasing grounding.')}>Resolve alert</button>}</li>)}</ul>{!data.alerts.length && <p>No condition alerts on this page.</p>}</section>
   <form className="panel" onSubmit={report}><h4>Report a technical issue</h4><fieldset disabled={busy}><label>Description<textarea name="description" required minLength={5} maxLength={2000} rows={3} /></label><label>Severity<select name="severity" defaultValue="warning"><option value="warning">Warning — maintenance review</option><option value="critical">Critical — ground this aircraft</option></select></label><button type="submit">Report issue</button></fieldset></form>
   {canService && <>
    <form className="panel" onSubmit={threshold}><h4>Flight-hour service threshold</h4><p>Enter the next service point in total lifetime flight hours. Leave blank to disable this threshold.</p><fieldset disabled={busy}><label>Next service at total flight hours<input name="hours" type="number" min="0.01" step="0.01" max="1000000000" defaultValue={data.due_seconds === null ? '' : data.due_seconds / 3600} /></label><button type="submit">Save service threshold</button></fieldset></form>
    {user.role === 'fleet_manager' && <form className="panel" onSubmit={rating}><h4>Battery cycle threshold</h4><fieldset disabled={busy}><label>Manufacturer-rated cycles<input name="rated" type="number" min="1" max="1000000000" step="1" defaultValue={data.battery_rated_cycles ?? ''} /></label><label>Warn at percentage of rated cycles<input name="fraction" type="number" min="0.01" max="100" step="0.01" required defaultValue={data.battery_alert_fraction * 100} /></label><button type="submit">Save battery threshold</button></fieldset></form>}
    <form className="panel" onSubmit={service}><h4>Record completed service</h4><fieldset disabled={busy}><label>Work performed and replaced parts<textarea name="summary" required minLength={5} maxLength={2000} rows={3} /></label>
     <p>Resolve inspected issues</p>{data.issues.filter(i => !i.resolved_at).map(i => <label className="mission-checkbox" key={i.id}><input name="issue_id" type="checkbox" value={i.id} />{i.description}</label>)}
     <label className="mission-checkbox"><input name="release" type="checkbox" />Release grounding after service</label><p>Release requires all critical issues to be resolved and telemetry faults to be cleared. The aircraft returns to unknown until fresh telemetry arrives.</p><button type="submit">Record service</button></fieldset></form>
   </>}
   <section className="panel"><h4>Reported issues</h4><ul className="maintenance-list">{data.issues.map(i => <li key={i.id}>{i.description}<span>{i.severity} · {i.resolved_at ? 'Resolved' : 'Open'} · {date(i.created_at)}</span></li>)}</ul>{!data.issues.length && <p>No issues on this page.</p>}</section>
   <section className="panel"><h4>Service history</h4><ul className="maintenance-list">{data.services.map(s => <li key={s.id}>{s.summary}<span>{date(s.created_at)} · {(s.flight_time_seconds / 3600).toFixed(1)} hours{s.released_grounding ? ' · Grounding released' : ''}</span></li>)}</ul>{!data.services.length && <p>No service records on this page.</p>}</section>
   <nav aria-label="Maintenance history pages" className="row-actions"><button className="secondary" disabled={offset === 0 || busy} onClick={() => setOffset(v => v - 100)}>Previous history</button><button className="secondary" disabled={busy || Math.max(data.alerts.length, data.issues.length, data.services.length) < 100} onClick={() => setOffset(v => v + 100)}>Older history</button></nav>
  </div>}
 </section>;
}
