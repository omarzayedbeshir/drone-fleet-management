import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { Maintenance } from './Maintenance';
import type { User } from './api';

const user: User = { id: 'tech', name: 'Technician', email: 'tech@test.local', organisation_id: 'org', role: 'maintenance_technician' };
it('reports a critical issue, reads notifications, and records inspected service', async () => {
 const actor = userEvent.setup();
 let reported = false; let serviced = false; let read = false;
 vi.stubGlobal('fetch', vi.fn(async (path: string, options?: RequestInit) => {
  if (path.includes('/drones?')) return Response.json({ drones: [{ id: 'drone', name: 'Surveyor' }], pagination: { has_more: false } });
  if (path.endsWith('/notifications/notice/read')) { read = true; return new Response(null, { status: 204 }); }
  if (path.includes('/maintenance/notifications?')) return Response.json({ notifications: reported ? [{ id: 'notice', drone_id: 'drone', message: 'Motor vibration', severity: 'critical', created_at: '2026-11-27T12:00:00Z', read_at: read ? '2026-11-27T12:01:00Z' : null }] : [] });
  if (path.endsWith('/maintenance/issues')) {
   expect(JSON.parse(String(options?.body))).toEqual({ description: 'Motor vibration', severity: 'critical' }); reported = true;
   return Response.json({ id: 'issue' }, { status: 201 });
  }
  if (path.endsWith('/maintenance/services')) {
   expect(JSON.parse(String(options?.body))).toEqual({ summary: 'Replaced motor', resolve_issue_ids: ['issue'], release_grounding: true, cost_minor: 1500, cost_currency: 'EGP' }); serviced = true;
   return Response.json({ id: 'service' }, { status: 201 });
  }
  if (path.includes('/maintenance?')) return Response.json({ status: reported && !serviced ? 'grounded' : 'unknown', flight_time_seconds: 3600, battery_cycles: 5, due_seconds: null, battery_rated_cycles: null, battery_alert_fraction: 0.8, alerts: [],
   issues: reported ? [{ id: 'issue', description: 'Motor vibration', severity: 'critical', resolved_at: serviced ? '2026-11-27T12:02:00Z' : null, created_at: '2026-11-27T12:00:00Z' }] : [],
   services: serviced ? [{ id: 'service', summary: 'Replaced motor', flight_time_seconds: 3600, released_grounding: true, created_at: '2026-11-27T12:02:00Z' }] : [] });
  throw new Error(`Unexpected request ${path}`);
 }));
 render(<Maintenance user={user} />);
 await actor.selectOptions(await screen.findByLabelText('Aircraft for maintenance'), await screen.findByRole('option', { name: 'Surveyor' }));
 await actor.type(await screen.findByLabelText('Description'), 'Motor vibration');
 await actor.selectOptions(screen.getByLabelText('Severity'), 'critical');
 await actor.click(screen.getByRole('button', { name: 'Report issue' }));
 await screen.findByText('Grounded — new mission assignments are blocked.');
 await actor.click(await screen.findByRole('button', { name: 'Mark as read' }));
 await screen.findByText('Read');
 await actor.type(await screen.findByLabelText('Work performed and replaced parts'), 'Replaced motor');
 await actor.type(screen.getByLabelText('Service cost in minor currency units (optional)'), '1500');
 await actor.type(screen.getByLabelText('Currency code (e.g. EGP)'), 'EGP');
 await actor.click(screen.getByRole('checkbox', { name: 'Motor vibration' }));
 await actor.click(screen.getByLabelText('Release grounding after service'));
 await actor.click(screen.getByRole('button', { name: 'Record service' }));
 await screen.findByText('Replaced motor');
 await waitFor(() => expect(screen.getByText('Current status: unknown')).toBeVisible());
});

it('shows pilot reporting while withholding service and threshold controls', async () => {
 vi.stubGlobal('fetch', vi.fn(async (path: string) => {
  if (path.includes('/drones?')) return Response.json({ drones: [{ id: 'drone', name: 'Surveyor' }], pagination: { has_more: false } });
  if (path.includes('/notifications?')) return Response.json({ notifications: [] });
  return Response.json({ status: 'available', flight_time_seconds: 0, battery_cycles: 0, due_seconds: null, battery_rated_cycles: null, battery_alert_fraction: 0.8, alerts: [], issues: [], services: [] });
 }));
 const actor = userEvent.setup(); render(<Maintenance user={{ ...user, role: 'pilot' }} />);
 await actor.selectOptions(await screen.findByLabelText('Aircraft for maintenance'), await screen.findByRole('option', { name: 'Surveyor' }));
 expect(await screen.findByRole('button', { name: 'Report issue' })).toBeVisible();
 expect(screen.queryByRole('button', { name: 'Record service' })).not.toBeInTheDocument();
 expect(screen.queryByRole('button', { name: 'Save service threshold' })).not.toBeInTheDocument();
});

it('keeps emergency acknowledgement separate from notification read status', async () => {
 let acknowledged = false;
 const actor = userEvent.setup();
 vi.stubGlobal('fetch', vi.fn(async (path: string) => {
  if (path.includes('/drones?')) return Response.json({ drones: [{ id: 'drone', name: 'Surveyor' }], pagination: { has_more: false } });
  if (path.endsWith('/alerts/emergency/acknowledge')) { acknowledged = true; return Response.json({ alert: { status: 'acknowledged' } }); }
  if (path.includes('/notifications?')) return Response.json({ notifications: [{ id: 'notice', drone_id: 'drone', message: 'Motor fault', severity: 'emergency', created_at: '2026-11-30T12:00:00Z', read_at: null }] });
  return Response.json({ status: 'grounded', flight_time_seconds: 0, battery_cycles: 0, due_seconds: null, battery_rated_cycles: null, battery_alert_fraction: 0.8,
   alerts: [{ id: 'emergency', code: 'manual:alarm', message: 'Motor fault', severity: 'emergency', status: acknowledged ? 'acknowledged' : 'open', escalation_level: 1, resolved_at: null }], issues: [], services: [] });
 }));
 render(<Maintenance user={user} />);
 await actor.selectOptions(await screen.findByLabelText('Aircraft for maintenance'), await screen.findByRole('option', { name: 'Surveyor' }));
 expect(await screen.findByText('Emergency')).toBeVisible();
 await actor.click(await screen.findByRole('button', { name: 'Acknowledge alert' }));
 await screen.findByText('Acknowledged · Escalation 1');
 expect(screen.getByRole('button', { name: 'Mark as read' })).toBeVisible();
 expect(screen.getByText('Grounded — new mission assignments are blocked.')).toBeVisible();
});

 it('records battery retirement and reloads the history', async () => {
  let retired = false;
  vi.stubGlobal('fetch', vi.fn(async (path: string, options?: RequestInit) => {
   if (path.includes('/drones?')) return Response.json({ drones: [{ id: 'drone', name: 'Surveyor' }], pagination: { has_more: false } });
   if (path.includes('/notifications?')) return Response.json({ notifications: [] });
   if (path.endsWith('/battery-retirements')) { expect(JSON.parse(String(options?.body))).toEqual({battery_serial:'BAT-123',reason:'Recycled safely'}); retired=true; return Response.json({}, {status:201}); }
   return Response.json({status:'available',flight_time_seconds:0,battery_cycles:10,due_seconds:null,battery_rated_cycles:null,battery_alert_fraction:0.8,alerts:[],issues:[],services:[],retirements:retired?[{id:'retired',battery_serial:'BAT-123',reason:'Recycled safely',retired_at:'2026-11-30T12:00:00Z',cycles_at_retirement:10}]:[]});
  }));
  const actor=userEvent.setup(); render(<Maintenance user={user} />);
  await actor.selectOptions(await screen.findByLabelText('Aircraft for maintenance'), await screen.findByRole('option',{name:'Surveyor'}));
  await actor.type(await screen.findByLabelText('Battery serial number'),'BAT-123');
  await actor.type(screen.getByLabelText('Retirement or disposal reason'),'Recycled safely');
  await actor.click(screen.getByRole('button',{name:'Record retirement'}));
  await screen.findByText('BAT-123 · Recycled safely');
 });
