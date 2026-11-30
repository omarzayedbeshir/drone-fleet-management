import { t, dateLocale } from './locales';
import { useEffect, useState } from 'react';
import { connectorApi, type ConnectorView } from './connectors';

const states = { pending: t("waiting_to_start_0bc8a5b"), starting: t("connecting_c1f3b71"), running: t("running_73989d9"), retrying: t("retrying_fabe33d"), completed: t("recording_completed_1532dff"), failed: t("needs_attention_a126722"), stopped: t("supervisor_unavailable_2fa5be0"), disabled: t("disabled_f4f4473") };
function timestamp(value?: string | null) { return !value || value.startsWith('0001-') ? t("not_reported_98e8568") : new Date(value).toLocaleString(dateLocale()); }
export function ConnectorPanel({ droneId, canManage }: { droneId: string; canManage: boolean }) {
  const [view, setView] = useState<ConnectorView | null>(null);
  const [profile, setProfile] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController(); let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const data = await connectorApi.get(droneId, controller.signal);
        if (active) {
          setView(previous => previous?.connector && data.connector && previous.connector.generation > data.connector.generation ? previous : data); setError('');
          setProfile(previous => previous || data.connector?.profile_id || data.profiles[0]?.id || '');
        }
      } catch (error) { if (active) setError(error instanceof Error ? error.message : t("could_not_load_connection_280ac65")); }
      finally { if (active) timer = setTimeout(load, 5000); }
    }
    void load();
    return () => { active = false; controller.abort(); clearTimeout(timer); };
  }, [droneId, refresh]);
  async function save(enabled: boolean, chosen = profile) {
    if (busy || !chosen) return;
    setBusy(true); setError(''); setNotice('');
    try {
      const data = await connectorApi.save(droneId, chosen, enabled);
      setView(data); setNotice(enabled ? t("connection_saved_the_supervisor_will_start_i_d4ed0c4") : t("connection_disabled_5f8f9ab"));
      setRefresh(value => value + 1);
    } catch (error) { setError(error instanceof Error ? error.message : t("could_not_save_connection_34e8464")); }
    finally { setBusy(false); }
  }
  const c = view?.connector;
  const selected = view?.profiles.find(item => item.id === (c?.profile_id || profile));
  return <section aria-label={t("telemetry_connection_d8e1b43")} className="connector-panel">
    <h4>{t("telemetry_connection_d8e1b43")}</h4>
    {error && <p role="alert" className="error">{error}</p>}
    {!view ? !error && <p>{t("loading_connection_f1e8532")}</p> : <>
      <p><strong>{c ? states[c.state] : t("not_configured_811931b")}</strong>{selected?.simulated ? t("simulated_source_b12c5e3") : ''}</p>
      {c && <>
        <p>{t("last_supervisor_update_c8e7498")}{timestamp(c.runtime_updated_at)}<br />{t("last_received_b50360d")}{timestamp(c.health.last_frame)}<br />{t("last_stored_30f2deb")}{timestamp(c.health.last_emitted)}</p>
        <p>{t("accepted_46a46be")}{c.health.accepted ?? 0}{t("rejected_1ebc829")}{c.health.rejected ?? 0}{t("dropped_031b8c3")}{c.health.dropped ?? 0}</p>
        {c.health.last_error && <p className="map-notice">{c.health.last_error}</p>}
      </>}
      {canManage && <>
        <label htmlFor={`connector-profile-${droneId}`}>{t("connection_profile_8598070")}</label>
        <select id={`connector-profile-${droneId}`} value={profile} disabled={busy} onChange={event => setProfile(event.target.value)}>
          {!profile && <option value="">{t("select_a_profile_b2d38c8")}</option>}
          {profile && !view.profiles.some(item => item.id === profile) && <option value={profile}>{t("unavailable_profile_6d7ac6a")}</option>}
          {view.profiles.map(item => <option key={item.id} value={item.id}>{item.label}{item.simulated ? t("simulated_3e4f538") : ''}</option>)}
        </select>
        {!view.profiles.length && <p>{t("no_connection_profiles_are_available_for_thi_2583d99")}</p>}
        <div className="dialog-actions">
          <button className="secondary" disabled={busy || !view.profiles.some(item => item.id === profile)} onClick={() => void save(true)}>{busy ? t("saving_56a2285") : c?.enabled ? t("save_and_restart_250cf18") : t("enable_connection_9ce643a")}</button>
          <button className="secondary" disabled={busy || !c?.enabled} onClick={() => void save(false, c!.profile_id)}>{t("disable_connection_7ecfed7")}</button>
        </div>
      </>}
    </>}
    {notice && <p role="status">{notice}</p>}
  </section>;
}
