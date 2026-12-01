import { t, dateLocale } from './locales';
import { useEffect, useState } from 'react';
import { apiRequest, ApiError } from './api';

type Baseline = { total: number; source: 'unknown' | 'telemetry' | 'simulated' | 'manual'; recorded_at: string | null; revision: number; note: string };
type Response = { battery_cycles: Baseline };
const sourceLabels = { unknown: t("unverified_baseline_5a5768d"), telemetry: t("telemetry_provided_413590d"), simulated: t("simulated_reading_a3e3396"), manual: t("documented_manual_reading_ab26dd7") };
export function BatteryCycles({ droneId, canRecord, vendor }: { droneId: string; canRecord: boolean; vendor?: string }) {
  const [reading, setReading] = useState<Baseline | null>(null);
  const [total, setTotal] = useState('');
  const [reason, setReason] = useState('');
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [conflict, setConflict] = useState(false);
  const [notice, setNotice] = useState('');
  const [reload, setReload] = useState(0);
  useEffect(() => {
    if (editing) return;
    const controller = new AbortController(); let active = true; let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const data = await apiRequest<Response>(`/drones/${encodeURIComponent(droneId)}/battery-cycles`, { signal: controller.signal });
        if (active) { setReading(data.battery_cycles); setTotal(String(data.battery_cycles.total)); setError(''); }
      } catch (error) { if (active) setError(error instanceof Error ? error.message : t("could_not_load_cycle_reading_a8e3925")); }
      finally { if (active) timer = setTimeout(load, 5000); }
    }
    void load(); return () => { active = false; controller.abort(); clearTimeout(timer); };
  }, [droneId, editing, reload]);
  async function record() {
    if (!reading || busy) return;
    const value = Number(total);
    if (!/^\d+$/.test(total) || !Number.isSafeInteger(value) || value < reading.total || value > 1000000000 || reason.trim().length < 5 || reason.trim().length > 500) {
      setError(t("enter_a_whole_number_total_at_least_as_large_3d36abb")); return;
    }
    setBusy(true); setError(''); setConflict(false);
    try {
      const data = await apiRequest<Response>(`/drones/${encodeURIComponent(droneId)}/battery-cycles`, { method: 'PUT', body: { total: value, expected_total: reading.total, expected_revision: reading.revision, reason: reason.trim() } });
      setReading(data.battery_cycles); setEditing(false); setReason(''); setNotice(t("cycle_baseline_recorded_active_managed_conne_193c0a7"));
    } catch (error) { setError(error instanceof Error ? error.message : t("could_not_record_the_baseline_28e1199")); setConflict(error instanceof ApiError && error.status === 409); }
    finally { setBusy(false); }
  }
  return <section aria-label={t("battery_cycle_baseline_acfcffe")} className="connector-panel">
    <h4>{t("battery_cycles_e3fce40")}</h4>
    {error && <p className="error" role="alert">{error}</p>}
    {!reading ? <p>{error ? t("cycle_reading_unavailable_0055e34") : t("loading_cycle_reading_a3edf8c")}</p> : <>
      <p><strong>{reading.total}</strong>{t("text_d3dacf8")}{sourceLabels[reading.source]}</p>
      {reading.source === 'unknown' && <p className="map-notice">{t("this_total_has_no_verified_source_bc9bed5")}{vendor === 'ardupilot' ? t("ardupilot_sitl_preserves_a_baseline_and_does_a77adf1") : t("record_a_documented_baseline_when_a_reliable_1d2dd64")}</p>}
      {reading.recorded_at && <p>{t("recorded_c777e7c")}<time dateTime={reading.recorded_at}>{new Date(reading.recorded_at).toLocaleString(dateLocale())}</time></p>}
      {reading.note && <p>{t("source_reference_af57bfb")}{reading.note}</p>}
      {canRecord && (!editing ? <button className="secondary" onClick={() => { setTotal(String(reading.total)); setEditing(true); setNotice(''); setError(''); }}>{t("record_cycle_baseline_82aec18")}</button> : <>
        <p>{t("use_a_verified_service_log_or_battery_record_ca9493a")}</p>
        <label htmlFor={`cycle-total-${droneId}`}>{t("verified_cumulative_cycles_232a7d1")}</label>
        <input id={`cycle-total-${droneId}`} type="number" min={reading.total} max={1000000000} step="1" value={total} disabled={busy} onChange={e => setTotal(e.target.value)} />
        <label htmlFor={`cycle-reason-${droneId}`}>{t("reading_source_or_reference_f686828")}</label>
        <input id={`cycle-reason-${droneId}`} type="text" maxLength={500} value={reason} disabled={busy} onChange={e => setReason(e.target.value)} />
        <div className="dialog-actions">
          <button className="secondary" disabled={busy || conflict} onClick={() => void record()}>{busy ? t("recording_72f9eb4") : t("save_baseline_reading_66fae98")}</button>
          <button className="secondary" disabled={busy} onClick={() => { setEditing(false); setError(''); setConflict(false); }}>{t("cancel_reading_51c9321")}</button>
          {conflict && <button className="secondary" disabled={busy} onClick={() => { setEditing(false); setConflict(false); setReload(value => value + 1); }}>{t("reload_cycle_reading_1b5297c")}</button>}
        </div>
      </>)}
    </>}
    {!reading && error && <button className="secondary" onClick={() => setReload(value => value + 1)}>{t("retry_cycle_reading_a8194aa")}</button>}
    {notice && <p role="status">{notice}</p>}
  </section>;
}
