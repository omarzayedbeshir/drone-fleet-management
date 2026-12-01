import { t, dateLocale } from './locales';
import { useEffect, useMemo, useState } from 'react';
import type { Drone } from './drones';
import { droneApi, statusLabels } from './drones';
import { positions, readTelemetry, type TelemetrySample } from './telemetry';
import { TelemetryMap } from './TelemetryMap';

type Feed = { samples: TelemetrySample[]; more: boolean; error?: string };
const timestamp = (value: string) => new Date(value).toLocaleString(dateLocale());
const measurement = (value: number | null | undefined, unit: string) => value == null ? t("not_reported_98e8568") : `${value.toFixed(1)} ${unit}`;

export function FleetMap({ drones }: { drones: Drone[] }) {
  const [feeds, setFeeds] = useState<Record<string, Feed>>({});
  const [selectedId, setSelectedId] = useState(drones[0]?.id ?? '');
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);
  const hasSnapshot = Object.keys(feeds).length > 0;

  useEffect(() => {
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    // Bound both the number of HTTP requests in flight and the history window.
    const results: Record<string, Feed> = {};
    let cursor = 0;
    async function worker() {
      while (cursor < drones.length && active) {
        const drone = drones[cursor++];
        try {
          const page = await readTelemetry(drone.id, controller.signal);
          results[drone.id] = { samples: page.samples, more: page.pagination.has_more };
        } catch (error) {
          if (active) results[drone.id] = { samples: [], more: false, error: error instanceof Error ? error.message : t("could_not_load_telemetry_8b56856") };
        }
      }
    }
    void Promise.all(Array.from({ length: Math.min(4, drones.length) }, worker)).then(() => {
      if (active) {
        setFeeds(previous => Object.fromEntries(Object.entries(results).map(([id, result]) => [id,
          result.error && previous[id] ? { ...previous[id], error: result.error } : result,
        ])));
        setLoading(false);
      }
    });
    return () => { active = false; controller.abort(); };
  }, [drones, refresh]);

  // Monitoring runs while the map is mounted and pauses when hidden. It makes
  // authenticated requests, so it intentionally keeps the session active.
  useEffect(() => {
    if (loading) return;
    const timer = window.setTimeout(() => { if (!document.hidden) setRefresh(value => value + 1); }, 5000);
    const visible = () => { if (!document.hidden) setRefresh(value => value + 1); };
    document.addEventListener('visibilitychange', visible);
    return () => { window.clearTimeout(timer); document.removeEventListener('visibilitychange', visible); };
  }, [loading, refresh]);

  const selected = drones.find(drone => drone.id === selectedId) ?? drones[0];
  const [current, setCurrent] = useState<{ id: string; status?: Drone['status']; error?: string } | null>(null);
  useEffect(() => {
    if (!selected) return;
    const controller = new AbortController(); let active = true;
    void droneApi.get(selected.id, controller.signal).then(({ drone }) => {
      if (active) setCurrent({ id: selected.id, status: drone.status });
    }).catch(() => {
      if (active) setCurrent({ id: selected.id, error: t("current_fleet_status_unavailable_86e7463") });
    });
    return () => { active = false; controller.abort(); };
  }, [selected?.id, refresh]);
  const currentStatus = current?.id === selected?.id ? current : null;
  const feed = selected ? feeds[selected.id] : undefined;
  const history = feed?.samples ?? [];
  const points = useMemo(() => positions(history), [history]);
  const point = points.at(-1);
  const sample = history[0];
  const aircraft = useMemo(() => drones.flatMap(drone => {
    const position = positions(feeds[drone.id]?.samples ?? []).at(-1);
    return position ? [{ drone, position }] : [];
  }), [drones, feeds]);

  return <section className="fleet-map" aria-label={t("fleet_telemetry_64fda59")}>
    <div className="map-heading">
      <div><h4>{t("position_telemetry_0c62bf3")}</h4><p>{t("aircraft_on_this_registry_page_last_100_obse_37ee5ad")}</p></div>
      <div className="map-controls">
        <span className="muted">{t("live_updates_every_5s_eedadf3")}</span>
        <button className="secondary" disabled={loading && !hasSnapshot} onClick={() => {
          if (loading) return;
          setRefresh(value => value + 1);
        }}>{t("refresh_telemetry_33d43db")}</button>
      </div>
    </div>
    <p role="status" className={hasSnapshot ? 'sr-only' : 'map-refresh-status'}>{loading ? t("updating_telemetry_e53bec8") : ''}</p>
    <div className="map-layout">
      <div className="map-main">
        <TelemetryMap aircraft={aircraft} selectedId={selected?.id ?? ''} selectedPosition={point} history={history} onSelect={setSelectedId} />
      </div>
      <aside className="map-sidebar" aria-label={t("aircraft_telemetry_details_c9c98db")}>
        <label htmlFor="map-aircraft">{t("aircraft_8be95cf")}</label>
        <select id="map-aircraft" value={selected?.id ?? ''} onChange={event => setSelectedId(event.target.value)}>{drones.map(drone => <option key={drone.id} value={drone.id}>{drone.name}</option>)}</select>
        {selected && <>
          <h4>{selected.name}</h4><p className="serial">{selected.serial_number}</p>
          <p>{t("current_fleet_status_bda38aa")}<strong>{currentStatus?.status ? statusLabels[currentStatus.status] : currentStatus?.error ? t("unavailable_2c9c1f7") : t("checking_820d600")}</strong></p>
          {currentStatus?.error && <p className="error">{currentStatus.error}</p>}
          {currentStatus?.status === 'unknown' && <p className="map-notice">{t("no_recent_telemetry_the_readings_and_positio_0843d86")}</p>}
          {currentStatus?.status === 'grounded' && <p className="map-notice">{t("grounded_in_the_registry_reported_telemetry__34be1d3")}</p>}
          {feed?.error && <p className="error" role="alert">{feed.error}{sample ? t("showing_the_last_loaded_readings_26a1418") : ''}</p>}
          {!sample ? <p className="map-notice">{loading && !hasSnapshot ? t("waiting_for_telemetry_431bd07") : t("no_telemetry_received_start_the_adapter_for__cbdd06d")}</p> : <>
            <p className="telemetry-time">{t("latest_observation_fb391cf")}<br /><time dateTime={sample.observed_at}>{timestamp(sample.observed_at)}</time></p>
            {sample.source === 'csv' && <p className="map-notice">{t("simulated_recorded_telemetry_d6fb1af")}</p>}
            <p className="muted">{t("last_stored_observation_reported_status_desc_77f4624")}</p>
            <dl className="telemetry-readings">
              <div><dt>{t("last_reported_status_f9c365a")}</dt><dd>{statusLabels[sample.status]}</dd></div>
              <div><dt>{t("battery_4a9be04")}</dt><dd>{measurement(sample.battery_percent, '%')}</dd></div>
              <div><dt>{t("altitude_msl_4fce83c")}</dt><dd>{measurement(sample.altitude_m, 'm')}</dd></div>
              <div><dt>{t("speed_2d2cb02")}</dt><dd>{measurement(sample.speed_mps, 'm/s')}</dd></div>
              <div><dt>{t("flight_time_1fb6eb9")}</dt><dd>{measurement(sample.flight_time_seconds / 3600, 'h')}</dd></div>
              <div><dt>{t("battery_cycles_e3fce40")}</dt><dd>{sample.battery_cycles}</dd></div>
            </dl>
            <p className="coordinate-reading">{point ? <>{t("last_gps_0f4fb5a")}{point.latitude.toFixed(6)}{t("text_d3bc9a3")}{point.longitude.toFixed(6)}<br />{timestamp(point.observed_at)}</> : t("gps_not_reported_in_this_window_904e1ab")}</p>
            {sample.latitude == null && point && <p className="map-notice">{t("the_latest_observation_has_no_gps_fix_the_ma_189d0f8")}</p>}
            <p className="muted">{t("faults_e9dbb4b")}{sample.fault_flags.length ? sample.fault_flags.join(', ') : t("none_reported_ed025e7")}</p>
          </>}
        </>}
        {Object.values(feeds).some(value => value.error) && <p className="error" role="status">{t("some_aircraft_could_not_load_select_an_aircr_6f6bdb6")}</p>}
      </aside>
    </div>
  </section>;
}
