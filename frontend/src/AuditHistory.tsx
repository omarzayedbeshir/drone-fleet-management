import { t, dateLocale } from './locales';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { apiRequest } from './api';

interface AuditEvent {
  id: string;
  organisation_id: string;
  actor_id: string;
  resource_type: string;
  resource_id: string;
  action: string;
  before_data: Record<string, unknown> | null;
  after_data: Record<string, unknown> | null;
  created_at: string;
}

interface AuditPage {
  events: AuditEvent[];
  next_before_id: string | null;
}

const dateTime = new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'medium' });
const emptyFilter = { organisation: '', resource: '' };
const uuidPattern = '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';

function auditPath(filter: typeof emptyFilter, before?: string, limit?: number) {
  const query = new URLSearchParams();
  if (filter.organisation) query.set('organisation_id', filter.organisation);
  if (filter.resource) query.set('resource_type', filter.resource);
  if (before) query.set('before_id', before);
  if (limit) query.set('limit', String(limit));
  return query.size ? `/audit-events?${query}` : '/audit-events';
}

function csvLine(fields: string[]) {
  return fields.map(field => `"${field.replaceAll('"', '""')}"`).join(',') + '\r\n';
}

export function AuditHistory({ administrator }: { administrator: boolean }) {
  const [draft, setDraft] = useState(emptyFilter);
  const [filter, setFilter] = useState(administrator ? null : emptyFilter);
  const [cursors, setCursors] = useState<string[]>([]);
  const [page, setPage] = useState<AuditPage | null>(null);
  const [loading, setLoading] = useState(!administrator);
  const [error, setError] = useState('');
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState('');
  const exportController = useRef<AbortController | null>(null);

  useEffect(() => () => exportController.current?.abort(), []);

  useEffect(() => {
    if (!filter) return;
    const controller = new AbortController();
    setLoading(true);
    setPage(null);
    setError('');
    apiRequest<AuditPage>(auditPath(filter, cursors.at(-1)), { signal: controller.signal })
      .then(result => { if (!controller.signal.aborted) setPage(result); })
      .catch(error => {
        if (!controller.signal.aborted) setError(error instanceof Error ? error.message : t("could_not_load_audit_history_529b958"));
      })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [filter, cursors]);

  function apply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCursors([]);
    setFilter({ organisation: draft.organisation.trim(), resource: draft.resource });
  }

  async function download() {
    if (!filter || exporting) return;
    const controller = new AbortController();
    exportController.current = controller;
    setExporting(true);
    setExportError('');
    try {
      const chunks: BlobPart[] = [csvLine(['Event ID', 'Organisation ID', 'Timestamp UTC', 'Actor ID', 'Resource type', 'Resource ID', 'Action', 'Before JSON', 'After JSON'])];
      let cursor: string | null = null;
      do {
        const result: AuditPage = await apiRequest<AuditPage>(auditPath(filter, cursor ?? undefined, 100), {
          signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        chunks.push(result.events.map(event => csvLine([
          event.id, event.organisation_id, event.created_at, event.actor_id, event.resource_type,
          event.resource_id, event.action, JSON.stringify(event.before_data), JSON.stringify(event.after_data),
        ])).join(''));
        cursor = result.next_before_id;
      } while (cursor);
      const url = URL.createObjectURL(new Blob(chunks, { type: 'text/csv;charset=utf-8' }));
      const link = document.createElement('a');
      link.href = url;
      link.download = 'aerosync-audit-history.csv';
      document.body.append(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 0);
    } catch {
      if (!controller.signal.aborted) setExportError(t("audit_export_failed"));
    } finally {
      if (!controller.signal.aborted) setExporting(false);
    }
  }

  return (
    <section className="registry" aria-labelledby="audit-title">
      <div className="registry-heading">
        <div>
          <h3 id="audit-title">{t("audit_history_5714d2e")}</h3>
          <p>{t("review_recorded_activity_and_inspect_what_ch_c031ef5")}</p>
        </div>
      </div>
      <form className="registry-filters" onSubmit={apply}>
        {administrator && <div>
          <label htmlFor="audit-organisation">{t("organisation_id_5f2c539")}</label>
          <input id="audit-organisation" required pattern={uuidPattern} value={draft.organisation}
            onChange={event => setDraft({ ...draft, organisation: event.target.value })} />
        </div>}
        <div>
          <label htmlFor="audit-resource">{t("resource_type_1782c3c")}</label>
          <select id="audit-resource" value={draft.resource}
            onChange={event => setDraft({ ...draft, resource: event.target.value })}>
            <option value="">{t("all_resource_types_49c3d46")}</option>
            <option value="organisation">{t("organisation_resource")}</option>
            <option value="user">{t("user_resource")}</option>
            <option value="mission">{t("missions_323ea30")}</option>
            <option value="drone">{t("aircraft_8be95cf")}</option>
            <option value="connector">{t("connectors_4b1e950")}</option>
            <option value="battery_cycles">{t("battery_cycles_e3fce40")}</option>
            <option value="flight_summary_settings">{t("daily_summary_settings_3e3cd4d")}</option>
          </select>
        </div>
        <button className="secondary" type="submit" disabled={exporting}>{t("load_events_6b8e35b")}</button>
        {Boolean(page?.events.length) && <button className="secondary" type="button" disabled={exporting}
          onClick={() => void download()}>{exporting ? t("preparing_csv_b2736b7") : t("download_csv_eaa216a")}</button>}
      </form>
      {loading && <p role="status">{t("loading_audit_events_813d812")}</p>}
      {exportError && <p role="alert" className="error">{exportError}</p>}
      {error && <p role="alert" className="error">{error}</p>}
      {page && <div className="registry-content audit-events">
        {page.events.length === 0 ? <p className="registry-state">{t("no_audit_events_match_this_selection_dd0833b")}</p> :
          page.events.map(event => <details key={event.id} className="audit-event">
            <summary>
              <span><strong>{event.resource_type.replaceAll('_', ' ')}{t("text_d3dacf8")}{event.action.replaceAll('_', ' ')}</strong>
                <time dateTime={event.created_at}>{dateTime.format(new Date(event.created_at))}</time>
              </span>
            </summary>
            <dl className="audit-identifiers">
              <div><dt>{t("event_id_894b1c7")}</dt><dd>{event.id}</dd></div>
              <div><dt>{t("actor_id_811bdf2")}</dt><dd>{event.actor_id}</dd></div>
              <div><dt>{t("resource_id_542bc18")}</dt><dd>{event.resource_id}</dd></div>
            </dl>
            <div className="audit-snapshots">
              <Snapshot title={t("before_74f3969")} data={event.before_data} />
              <Snapshot title={t("after_79ba5e1")} data={event.after_data} />
            </div>
          </details>)}
        {(cursors.length > 0 || page.next_before_id) && <nav className="mission-pagination" aria-label={t("audit_pages_9a84c87")}>
          <button className="secondary" disabled={cursors.length === 0}
            onClick={() => setCursors(values => values.slice(0, -1))}>{t("previous_50f9428")}</button>
          <span>{t("page_108d9ea")}{cursors.length + 1}</span>
          <button className="secondary" disabled={!page.next_before_id}
            onClick={() => {
              if (page.next_before_id) setCursors([...cursors, page.next_before_id]);
            }}>{t("next_bc98198")}</button>
        </nav>}
      </div>}
    </section>
  );
}

function Snapshot({ title, data }: { title: string; data: AuditEvent['before_data'] }) {
  return <div>
    <h4>{title}</h4>
    {data ? <pre>{JSON.stringify(data, null, 2)}</pre> : <p>{t("no_snapshot_recorded_55a4121")}</p>}
  </div>;
}
