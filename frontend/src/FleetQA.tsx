import { t, dateLocale } from './locales';
import { useEffect, useState, type FormEvent } from 'react';
import { apiRequest } from './api';

interface Source {
  number: number;
  type: 'aircraft' | 'mission' | 'telemetry';
  id: string;
  data: Record<string, string | number | boolean | null>;
}
interface Result {
  status: 'answered' | 'insufficient_data' | 'limit_reached' | 'unavailable' | 'disabled';
  answer: string;
  sources: Source[];
  resets_at?: string;
}

const fieldLabels: Record<string, string> = {
  name: t("aircraft_name_601b7c3"), aircraft_name: t("aircraft_name_601b7c3"), vendor: t("vendor_d96159f"), model: t("model_68c2cc7"),
  last_recorded_status: t("last_recorded_status_6b8b189"), last_telemetry_at: t("last_telemetry_866b246"),
  flight_time_seconds: t("cumulative_flight_time_seconds_5dc524b"), battery_cycles: t("battery_cycles_e3fce40"),
  starts_at: t("scheduled_start_5984359"), ends_at: t("scheduled_end_7939a8a"), cancelled_at: t("cancelled_at_18034cc"),
  near_populated_area: t("near_a_populated_area_58888a2"), observed_at: t("observed_at_2c8807a"), observed_status: t("observed_status_b13b2c6"),
  source: t("telemetry_source_309e717"), fault_count: t("fault_flags_recorded_c3558ff"), next_observed_at: t("next_observation_2d3c17a"),
  next_observed_status: t("next_recorded_status_fd44202"),
};

const sourceLabels = { aircraft: t("aircraft_8be95cf"), mission: t("mission_e4698d4"), telemetry: t("telemetry_6dd4fe8") };

function fieldValue(value: Source['data'][string]) {
  if (value === null) return '—';
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  return String(value);
}

export function FleetQA() {
  const [question, setQuestion] = useState('');
  const [asked, setAsked] = useState('');
  const [result, setResult] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [savingPreference, setSavingPreference] = useState(false);
  const [preferenceError, setPreferenceError] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{enabled: boolean}>('/ai-settings', {signal: controller.signal})
      .then(value => { if (!controller.signal.aborted) setEnabled(value.enabled); })
      .catch(() => { if (!controller.signal.aborted) setPreferenceError(t('ai_preference_error')); });
    return () => controller.abort();
  }, []);
  async function savePreference(value: boolean) {
    setSavingPreference(true); setPreferenceError('');
    try { await apiRequest('/ai-settings', {method: 'PUT', body: {enabled: value}}); setEnabled(value); setResult(null); }
    catch { setPreferenceError(t('ai_preference_error')); }
    finally { setSavingPreference(false); }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = question.trim();
    if (busy || !value || enabled !== true || savingPreference) return;
    setBusy(true);
    setAsked(value);
    setResult(null);
    try {
      setResult(await apiRequest<Result>('/fleet-qa', { method: 'POST', body: { question: value } }));
    } catch {
      setResult({ status: 'unavailable', answer: '', sources: [] });
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="registry" aria-labelledby="fleet-qa-title">
      <div className="registry-heading"><h3 id="fleet-qa-title">{t("fleet_q_a_0e7baae")}</h3></div>
      <div className="panel"><label className="mission-checkbox"><input type="checkbox" checked={enabled === true} disabled={enabled === null || savingPreference || busy} onChange={event => void savePreference(event.target.checked)} />{t('ai_preference_label')}</label><p>{t('ai_preference_help')}</p>{preferenceError && <p role="alert" className="error">{preferenceError}</p>}{enabled === false && <p role="status">{t('ai_disabled')}</p>}</div>
      <form className="panel mission-editor" onSubmit={submit} aria-busy={busy}>
        <div className="mission-fields">
          <label className="mission-wide">{t("question_about_your_fleet_d54fe15")}<textarea value={question} rows={3} required maxLength={500} disabled={busy || enabled !== true || savingPreference}
              onChange={event => setQuestion(event.target.value)} aria-describedby="fleet-qa-scope"
              placeholder={t("what_was_the_last_recorded_status_of_surveyo_c55c237")} />
          </label>
        </div>
        <p id="fleet-qa-scope">{t("asking_sends_your_question_and_selected_airc_977cf73")}</p>
        <div className="row-actions">
          <button type="submit" disabled={busy || !question.trim() || enabled !== true || savingPreference}>{busy ? t("asking_claude_0186e68") : t("ask_claude_685613e")}</button>
        </div>
      </form>
      {result && <section className="panel" aria-labelledby="fleet-qa-answer">
        <h4 id="fleet-qa-answer">{asked}</h4>
        {result.status === 'disabled' && <p role="status">{t('ai_disabled')}</p>}
        {result.status === 'unavailable' && <p role="status">{t("fleet_q_a_is_unavailable_try_again_later_2841319")}</p>}
        {result.status === 'insufficient_data' && <p role="status">{t("the_available_aircraft_mission_and_telemetry_7404bfa")}</p>}
        {result.status === 'limit_reached' && <p role="status">{t("your_organisation_has_reached_its_daily_ques_15f53e8")}{result.resets_at && t("question_limit_resets", { time: new Date(result.resets_at).toLocaleString(dateLocale()) })}
        </p>}
        {result.status === 'answered' && <>
          <p role="status" className="fleet-qa-answer">{result.answer}</p>
          <h4>{t("source_records_c2ca29d")}</h4>
          {result.sources.map(source => <details className="audit-event" key={`${source.type}:${source.id}`}>
            <summary>{t("text_1e5c2f3")}{source.number}{t("text_01af913")}{sourceLabels[source.type]}{t("text_d3dacf8")}{source.data.name ?? source.data.aircraft_name}
            </summary>
            <dl className="audit-identifiers">
              <div><dt>{source.type === 'telemetry' ? t("aircraft_id_d4fd167") : t("record_id_4686c92")}</dt><dd>{source.id}</dd></div>
              {Object.entries(source.data).map(([field, value]) => <div key={field}>
                <dt>{fieldLabels[field] ?? field}</dt><dd>{fieldValue(value)}</dd>
              </div>)}
            </dl>
          </details>)}
        </>}
      </section>}
    </section>
  );
}
