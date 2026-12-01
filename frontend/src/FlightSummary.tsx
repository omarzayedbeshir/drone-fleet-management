import { t, dateLocale } from './locales';
import { useEffect, useId, useState, type FormEvent } from 'react';
import { apiRequest } from './api';

interface Counts {
  observations: number;
  in_mission_observations: number;
}

interface Report {
  day: string;
  status: 'no_data' | 'facts_only' | 'ai_generated' | 'ai_unavailable' | 'ai_not_configured';
  narrative: string;
  facts: Counts & { aircraft_with_telemetry: number; aircraft_observed_in_mission: number };
  sources: (Counts & {
    drone_id: string;
    drone_name: string;
    first_observation: string;
    last_observation: string;
  })[];
}

interface Schedule {
  enabled: boolean;
  latest: { report: Report; delivered_at: string } | null;
}

const schedulePath = '/flight-summary/schedule';
const utcTime = new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' });

export function FlightSummary() {
  const [day, setDay] = useState(() => new Date(Date.now() - 86_400_000).toISOString().slice(0, 10));
  const [useAI, setUseAI] = useState(false);
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function generate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setReport(null);
    setError('');
    try {
      setReport(await apiRequest<Report>('/flight-summary', { method: 'POST', body: { day, use_ai: useAI } }));
    } catch (error) {
      setError(error instanceof Error ? error.message : t("could_not_generate_the_flight_summary_bb69564"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="registry" aria-labelledby="flight-summary-title">
      <div className="registry-heading"><h3 id="flight-summary-title">{t("daily_flight_summary_1a75f72")}</h3></div>
      <ScheduledSummary />
      <form className="panel mission-editor" onSubmit={generate} aria-busy={busy}>
        <fieldset className="mission-fields" disabled={busy}>
          <label>{t("reporting_day_utc_5e40135")}<input type="date" value={day} min="1970-01-01" max={new Date().toISOString().slice(0, 10)}
              onChange={event => setDay(event.target.value)} required />
          </label>
          <label className="mission-wide mission-checkbox">
            <input type="checkbox" checked={useAI} onChange={event => setUseAI(event.target.checked)} />{t("send_aggregate_counts_to_anthropic_to_write__521e5b6")}</label>
        </fieldset>
        <div className="row-actions">
          <button type="submit" disabled={busy}>{busy ? t("generating_11edad7") : t("generate_summary_edd0f4b")}</button>
        </div>
      </form>
      {error && <p role="alert" className="error">{error}</p>}
      {report && <SummaryReport report={report} />}
    </section>
  );
}

function ScheduledSummary() {
  const [schedule, setSchedule] = useState<Schedule | null>(null);
  const [refresh, setRefresh] = useState(0);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError('');
    apiRequest<Schedule>(schedulePath, { signal: controller.signal })
      .then(result => { if (!controller.signal.aborted) setSchedule(result); })
      .catch(() => { if (!controller.signal.aborted) setError(t("could_not_load_daily_delivery_settings_351b775")); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [refresh]);

  async function toggle(enabled: boolean) {
    if (saving || loading) return;
    setSaving(true);
    setError('');
    try {
      await apiRequest<void>(schedulePath, { method: 'PUT', body: { enabled } });
      setSchedule(value => value && { ...value, enabled });
      setRefresh(value => value + 1);
    } catch (error) {
      setError(error instanceof Error ? error.message : t("could_not_save_daily_delivery_settings_18ceea2"));
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="panel mission-editor" aria-labelledby="daily-delivery-title">
      <h4 id="daily-delivery-title">{t("automatic_daily_delivery_944ac32")}</h4>
      <p id="daily-delivery-help">{t("receive_the_previous_day_s_report_here_by_01_9e57eef")}</p>
      {loading && <p role="status">{t("checking_daily_delivery_1691bc3")}</p>}
      {error && <p role="alert" className="error">{error}</p>}
      {schedule && <div className="mission-fields">
        <label className="mission-wide mission-checkbox">
          <input type="checkbox" checked={schedule.enabled} disabled={loading || saving} aria-describedby="daily-delivery-help"
            onChange={event => void toggle(event.target.checked)} />{t("enable_daily_delivery_for_this_organisation_3545046")}</label>
      </div>}
      <div className="row-actions">
        <button className="secondary" disabled={loading || saving} onClick={() => setRefresh(value => value + 1)}>{t("refresh_deliveries_0538ca0")}</button>
      </div>
      {schedule?.latest ? <details className="audit-event">
        <summary>{t("latest_delivery_e4fdcd7")}{schedule.latest.report.day}{t("utc_5718638")}</summary>
        <SummaryReport report={schedule.latest.report} />
      </details> : schedule?.enabled && <p>{t("no_report_has_arrived_yet_68ff814")}</p>}
    </section>
  );
}

function SummaryReport({ report }: { report: Report }) {
  const title = useId();
  const sourcesTitle = useId();
  return <section className="panel" aria-labelledby={title}>
    <h4 id={title}>{t("summary_for_ca574ce")}{report.day}{t("utc_5718638")}</h4>
    {report.status === 'ai_generated' && <p>{t("wording_generated_by_claude_f281c10")}</p>}
    {report.status === 'ai_not_configured' && <p role="status">{t("claude_wording_is_disabled_until_anthropic_i_477e6ea")}</p>}
    {report.status === 'ai_unavailable' && <p role="status">{t("claude_wording_is_unavailable_the_recorded_f_5d77c88")}</p>}
    <p role="status">{report.narrative}</p>
    {report.sources.length > 0 && <>
      <dl className="audit-identifiers">
        <div><dt>{t("aircraft_with_telemetry_df6c3f6")}</dt><dd>{report.facts.aircraft_with_telemetry}</dd></div>
        <div><dt>{t("aircraft_observed_in_mission_2b4f17b")}</dt><dd>{report.facts.aircraft_observed_in_mission}</dd></div>
        <div><dt>{t("telemetry_observations_fff551a")}</dt><dd>{report.facts.observations}</dd></div>
        <div><dt>{t("in_mission_observations_e7b2b9b")}</dt><dd>{report.facts.in_mission_observations}</dd></div>
      </dl>
      <h4 id={sourcesTitle}>{t("source_telemetry_08a95df")}</h4>
      <div className="mission-table-wrap" tabIndex={0} role="region" aria-labelledby={sourcesTitle}>
        <table className="mission-table">
          <thead><tr><th scope="col">{t("aircraft_8be95cf")}</th><th scope="col">{t("first_observation_utc_ddb63f0")}</th>
            <th scope="col">{t("last_observation_utc_ae90b50")}</th><th scope="col">{t("observations_461ebaa")}</th><th scope="col">{t("in_mission_837f560")}</th></tr></thead>
          <tbody>{report.sources.map(source => <tr key={source.drone_id}>
            <th scope="row">{source.drone_name}</th>
            <td>{utcTime.format(new Date(source.first_observation))}</td>
            <td>{utcTime.format(new Date(source.last_observation))}</td>
            <td>{source.observations}</td><td>{source.in_mission_observations}</td>
          </tr>)}</tbody>
        </table>
      </div>
    </>}
  </section>;
}
