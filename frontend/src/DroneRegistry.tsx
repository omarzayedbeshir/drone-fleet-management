import { t, dateLocale } from './locales';
import { BatteryCycles } from './BatteryCycles';
import { ConnectorPanel } from './ConnectorPanel';
import { lazy, Suspense, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react';
import {
  droneApi, emptyFilters, normalizeMetadata, statusLabels, validateMetadata, vendorLabels,
  type Drone, type DroneFilters, type DroneMetadata, type DronePage, type DroneStatus, type Vendor,
} from './drones';

const FleetMap = lazy(() => import('./FleetMap').then(module => ({ default: module.FleetMap })));

function message(error: unknown) { return error instanceof Error ? error.message : t("please_try_again_83a6fd7"); }
function date(value: string | null) {
  if (!value) return t("no_telemetry_yet_2608da4");
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? t("unknown_bc7819b") : new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(parsed);
}
function Status({ value }: { value: DroneStatus }) {
  return <span className={`status-badge status-${value}`}>{statusLabels[value]}</span>;
}

type Selection = { id: string; mode: 'view' | 'edit' | 'delete' } | { mode: 'create' } | null;

export function DroneRegistry({ canManage, canRecordCycles = canManage }: { canManage: boolean; canRecordCycles?: boolean }) {
  const [draft, setDraft] = useState<DroneFilters>({ ...emptyFilters });
  const [filters, setFilters] = useState<DroneFilters>({ ...emptyFilters });
  const [offset, setOffset] = useState(0);
  const [limit, setLimit] = useState(20);
  const [refresh, setRefresh] = useState(0);
  const [page, setPage] = useState<DronePage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [selection, setSelection] = useState<Selection>(null);
  const [showMap, setShowMap] = useState(false);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const focusAfterRefresh = useRef(false);
  const vendors = { ...vendorLabels, ...Object.fromEntries((page?.vendors ?? []).map(v => [v.code, v.label])) };
  const hasFilters = Boolean(filters.q || filters.vendor || filters.status);

  useEffect(() => {
    const controller = new AbortController();
    let active = true;
    setLoading(true); setError('');
    droneApi.list(filters, limit, offset, controller.signal)
      .then(data => {
        if (!active) return;
        // Recover a page emptied by a deletion in another tab or session.
        if (data.drones.length === 0 && offset > 0) { setOffset(Math.max(0, offset - limit)); return; }
        setPage(data);
      })
      .catch(error => { if (active) setError(message(error)); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [filters, limit, offset, refresh]);

  useEffect(() => {
    if (!loading && (page || error) && focusAfterRefresh.current) {
      headingRef.current?.focus();
      focusAfterRefresh.current = false;
    }
  }, [loading, page, error]);

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setFilters({ ...draft, q: draft.q.trim() }); setOffset(0);
  }
  function clearFilters() { setDraft({ ...emptyFilters }); setFilters({ ...emptyFilters }); setOffset(0); }
  function saved(drone: Drone, created: boolean) {
    focusAfterRefresh.current = true;
    setSelection(null); setNotice(t(created ? "drone_registered" : "drone_updated",{name:drone.name}));
    if (created) clearFilters();
    setRefresh(value => value + 1);
  }
  function removed(drone: Drone) {
    focusAfterRefresh.current = true;
    setSelection(null); setNotice(t("drone_removed",{name:drone.name}));
    if (page?.drones.length === 1 && offset > 0) setOffset(Math.max(0, offset - limit));
    setRefresh(value => value + 1);
  }

  return (
    <section className="registry" aria-labelledby="registry-title">
      <div className="registry-heading">
        <div>
          <p className="eyebrow">{t("operations_aircraft_8e6c13a")}</p>
          <h3 id="registry-title" ref={headingRef} tabIndex={-1}>{t("drone_registry_02cd6b8")}</h3>
          <p>{canManage ? t("aircraft_registration_details_and_latest_rep_1a40a7e") : canRecordCycles ? t("browse_your_fleet_and_record_documented_batt_7b9349a") : t("browse_your_organisation_s_registered_aircra_54bcd38")}</p>
        </div>
        <div className="registry-actions">
          <button className="secondary" aria-expanded={showMap} aria-controls="fleet-map-panel" onClick={() => setShowMap(value => !value)}>{showMap ? t("hide_map_a58850c") : t("show_map_f34d2fb")}</button>
          <button className="secondary" disabled={loading} onClick={() => setRefresh(value => value + 1)}>{loading ? t("refreshing_9614117") : t("refresh_56e3bad")}</button>
          {canManage && <button onClick={() => setSelection({ mode: 'create' })}><span aria-hidden="true">{t("text_f81b8f1")}</span>{t("register_drone_f260e13")}</button>}
        </div>
      </div>
      <form className="registry-filters" onSubmit={applyFilters} aria-label={t("filter_drones_06a0a4e")}>
        <div className="search-field">
          <label htmlFor="drone-search">{t("search_aircraft_e3d06f9")}</label>
          <input id="drone-search" type="search" placeholder={t("name_model_or_serial_number_ce3c816")} maxLength={200}
            value={draft.q} onChange={event => setDraft({ ...draft, q: event.target.value })} />
        </div>
        <div>
          <label htmlFor="vendor-filter">{t("vendor_d96159f")}</label>
          <select id="vendor-filter" value={draft.vendor} onChange={event => setDraft({ ...draft, vendor: event.target.value as Vendor | '' })}>
            <option value="">{t("all_vendors_5eae538")}</option>
            {Object.entries(vendors).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </div>
        <div>
          <label htmlFor="status-filter">{t("status_bae7d5b")}</label>
          <select id="status-filter" value={draft.status} onChange={event => setDraft({ ...draft, status: event.target.value as DroneStatus | '' })}>
            <option value="">{t("all_statuses_6405179")}</option>
            {Object.entries(statusLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </div>
        <button className="secondary" type="submit">{t("apply_filters_926161d")}</button>
        {(hasFilters || draft.q || draft.vendor || draft.status) && <button className="text-button" type="button" onClick={clearFilters}>{t("clear_719ea39")}</button>}
      </form>
      {notice && <p className="success" role="status">{notice}</p>}
      {showMap && <div id="fleet-map-panel">
        {page?.drones.length ? <Suspense fallback={<p role="status">{t("loading_map_8f267ad")}</p>}><FleetMap drones={page.drones} /></Suspense> : <p className="map-notice">{loading ? t("loading_aircraft_e5c209d") : t("no_aircraft_on_this_registry_page_register_a_edbe6a7")}</p>}
      </div>}
      <div className="registry-content" aria-busy={loading}>
        <div className="table-heading"><span>{t("registered_aircraft_4d77f60")}</span><span className="muted">{t("latest_reported_values_refresh_to_update_c7215d2")}</span></div>
        {loading ? <p className="registry-state" role="status">{t("loading_your_fleet_1a08db6")}</p> : error ? (
          <div className="registry-state"><p className="error" role="alert">{error}</p><button className="secondary" onClick={() => setRefresh(value => value + 1)}>{t("retry_loading_fleet_4eece22")}</button></div>
        ) : page && page.drones.length === 0 ? (
          <div className="registry-state">
            <h4>{hasFilters ? t("no_matching_aircraft_aab77eb") : t("your_registry_is_empty_81a028e")}</h4>
            <p>{hasFilters ? t("try_another_search_or_clear_your_filters_f086dc6") : canManage ? t("register_your_first_drone_to_start_building__848559d") : t("your_fleet_manager_has_not_registered_any_dr_8cc210d")}</p>
            {hasFilters ? <button className="secondary" onClick={clearFilters}>{t("clear_filters_4122267")}</button> : canManage && <button onClick={() => setSelection({ mode: 'create' })}>{t("register_your_first_drone_26395d7")}</button>}
          </div>
        ) : page && (
          <>
            <div className="table-scroll" tabIndex={0} role="region" aria-label={t("registered_aircraft_table_f73b87a")}>
              <table>
                <caption className="sr-only">{t("registered_aircraft_in_your_organisation_86c5ec6")}</caption>
                <thead><tr><th scope="col">{t("aircraft_8be95cf")}</th><th scope="col">{t("vendor_d96159f")}</th><th scope="col">{t("serial_number_a5349d6")}</th><th scope="col">{t("status_bae7d5b")}</th><th scope="col">{t("last_telemetry_866b246")}</th><th scope="col">{t("actions_c3cd636")}</th></tr></thead>
                <tbody>{page.drones.map(drone => (
                  <tr key={drone.id}>
                    <th scope="row"><span className="aircraft-name">{drone.name}</span><span className="aircraft-model">{drone.model}</span></th>
                    <td>{vendors[drone.vendor] ?? drone.vendor}</td>
                    <td className="serial">{drone.serial_number}</td>
                    <td><Status value={drone.status} /></td>
                    <td>{date(drone.last_telemetry_at)}</td>
                    <td><div className="row-actions">
                      <button className="text-button" aria-label={t("view_drone_details",{name:drone.name})} onClick={() => setSelection({ id: drone.id, mode: 'view' })}>{t("view_69bd4ef")}</button>
                      {canManage && <>
                        <button className="text-button" aria-label={t("edit_drone_named",{name:drone.name})} onClick={() => setSelection({ id: drone.id, mode: 'edit' })}>{t("edit_5301648")}</button>
                        <button className="text-button danger-text" aria-label={t("remove_drone_named",{name:drone.name})} onClick={() => setSelection({ id: drone.id, mode: 'delete' })}>{t("remove_e963907")}</button>
                      </>}
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </div>
            <div className="pagination">
              <p role="status">{t("showing_85a4af0")}{offset + 1}{t("text_0e467cb")}{offset + page.drones.length}{hasFilters ? t("matching_aircraft_8764934") : t("aircraft_d969d0f")}</p>
              <div className="page-controls">
                <label htmlFor="page-size">{t("per_page_e9a1383")}</label>
                <select id="page-size" value={limit} onChange={event => { setLimit(Number(event.target.value)); setOffset(0); }}>
                  {[10, 20, 50, 100].map(value => <option key={value} value={value}>{value}</option>)}
                </select>
                <button className="secondary" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>{t("previous_50f9428")}</button>
                <button className="secondary" disabled={!page.pagination.has_more} onClick={() => setOffset(offset + limit)}>{t("next_bc98198")}</button>
              </div>
            </div>
          </>
        )}
      </div>
      {selection?.mode === 'create' && <DroneEditor vendors={vendors} onClose={() => setSelection(null)} onSaved={drone => saved(drone, true)} />}
      {selection && selection.mode !== 'create' && <DroneDialog key={`${selection.id}:${selection.mode}`} id={selection.id} mode={selection.mode} vendors={vendors} canManage={canManage} canRecordCycles={canRecordCycles}
        onClose={() => setSelection(null)} onMode={mode => setSelection({ id: selection.id, mode })} onSaved={drone => saved(drone, false)} onRemoved={removed} />}
    </section>
  );
}

function Modal({ title, children, onClose, busy = false }: { title: string; children: ReactNode; onClose: () => void; busy?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  useEffect(() => {
    const dialog = ref.current!;
    const previous = document.activeElement;
    dialog.showModal();
    dialog.querySelector<HTMLElement>('[data-autofocus]')?.focus();
    return () => {
      dialog.close();
      if (previous instanceof HTMLElement && document.contains(previous)) previous.focus();
    };
  }, []);
  return (
    <dialog ref={ref} className="registry-dialog" aria-labelledby={titleID} onCancel={event => { event.preventDefault(); if (!busy) onClose(); }}>
      <div className="dialog-heading"><h2 id={titleID}>{title}</h2><button type="button" className="text-button" aria-label={t("close_dialog_7b29020")} disabled={busy} onClick={onClose}>{t("close_bbfa773")}</button></div>
      {children}
    </dialog>
  );
}

function DroneEditor({ initial, vendors, onClose, onSaved }: { initial?: Drone; vendors: Record<string, string>; onClose: () => void; onSaved: (drone: Drone) => void }) {
  const [values, setValues] = useState<DroneMetadata>(initial ? { name: initial.name, vendor: initial.vendor, model: initial.model, serial_number: initial.serial_number } : { name: '', vendor: 'dji', model: '', serial_number: '' });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const prefix = useId();
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (busy) return;
    const data = normalizeMetadata(values);
    const invalid = validateMetadata(data);
    if (invalid) { setError(invalid); return; }
    const patch = initial ? Object.fromEntries(Object.entries(data).filter(([key, value]) => value !== initial[key as keyof DroneMetadata])) as Partial<DroneMetadata> : null;
    if (patch && Object.keys(patch).length === 0) { setError(t("change_at_least_one_field_before_saving_ae47479")); return; }
    setBusy(true); setError('');
    try {
      const response = initial ? await droneApi.update(initial.id, patch!) : await droneApi.create(data);
      onSaved(response.drone);
    } catch (error) { setError(message(error)); }
    finally { setBusy(false); }
  }
  return (
    <Modal title={initial ? t("edit_drone_1d19a29") : t("register_drone_f260e13")} onClose={onClose} busy={busy}>
      <p>{initial ? t("update_aircraft_details_operational_status_i_a929a7b") : t("add_an_aircraft_to_your_organisation_its_sta_b23b232")}</p>
      <form onSubmit={submit} aria-busy={busy}>
        <label htmlFor={`${prefix}-name`}>{t("drone_name_8eac3a8")}</label>
        <input id={`${prefix}-name`} autoFocus data-autofocus required maxLength={400} value={values.name} disabled={busy} onChange={event => setValues({ ...values, name: event.target.value })} />
        <label htmlFor={`${prefix}-vendor`}>{t("vendor_d96159f")}</label>
        <select id={`${prefix}-vendor`} value={values.vendor} disabled={busy} onChange={event => setValues({ ...values, vendor: event.target.value as Vendor })}>
          {Object.entries(vendors).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
        <label htmlFor={`${prefix}-model`}>{t("model_68c2cc7")}</label>
        <input id={`${prefix}-model`} required maxLength={400} value={values.model} disabled={busy} onChange={event => setValues({ ...values, model: event.target.value })} />
        <label htmlFor={`${prefix}-serial`}>{t("serial_number_a5349d6")}</label>
        <input id={`${prefix}-serial`} required maxLength={400} value={values.serial_number} disabled={busy} onChange={event => setValues({ ...values, serial_number: event.target.value })} />
        {error && <p role="alert" className="error">{error}</p>}
        <div className="dialog-actions"><button className="secondary" type="button" disabled={busy} onClick={onClose}>{t("cancel_77dfd21")}</button><button type="submit" disabled={busy}>{busy ? t("saving_56a2285") : initial ? t("save_changes_179359b") : t("register_aircraft_26f60fb")}</button></div>
      </form>
    </Modal>
  );
}

function DroneDialog({ id, mode, canManage, canRecordCycles, vendors, onClose, onMode, onSaved, onRemoved }: {
  id: string; mode: 'view' | 'edit' | 'delete'; canManage: boolean; canRecordCycles: boolean; vendors: Record<string, string>; onClose: () => void;
  onMode: (mode: 'view' | 'edit' | 'delete') => void; onSaved: (drone: Drone) => void; onRemoved: (drone: Drone) => void;
}) {
  const [drone, setDrone] = useState<Drone | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let active = true; const controller = new AbortController();
    setError(''); setDrone(null);
    droneApi.get(id, controller.signal).then(data => { if (active) setDrone(data.drone); }).catch(error => { if (active) setError(message(error)); });
    return () => { active = false; controller.abort(); };
  }, [id, retry]);
  useEffect(() => {
    if (mode !== 'view') return;
    const controller = new AbortController(); let active = true; let loading = false;
    const timer = window.setInterval(async () => {
      if (loading) return;
      loading = true;
      try {
        const data = await droneApi.get(id, controller.signal);
        if (active) setDrone(data.drone);
      } catch { /* Keep the last loaded aircraft; connector health reports independently. */ }
      finally { loading = false; }
    }, 5000);
    return () => { active = false; controller.abort(); window.clearInterval(timer); };
  }, [id, mode]);
  async function remove() {
    if (!drone || busy) return;
    setBusy(true); setError('');
    try { await droneApi.remove(id); onRemoved(drone); }
    catch (error) { setError(message(error)); }
    finally { setBusy(false); }
  }
  if (mode === 'edit' && drone) return <DroneEditor vendors={vendors} initial={drone} onClose={onClose} onSaved={onSaved} />;
  return (
    <Modal title={mode === 'delete' ? t("remove_drone_90331d1") : t("aircraft_details_a13e333")} onClose={onClose} busy={busy}>
      {!drone ? error ? <><p role="alert" className="error">{error}</p><button className="secondary" onClick={() => setRetry(value => value + 1)}>{t("retry_loading_aircraft_d8ed689")}</button></> : <p role="status">{t("loading_aircraft_e5c209d")}</p> : mode === 'delete' ? (
        <>
          <p>{t("remove_1680e3e")}<strong>{drone.name}</strong>{t("text_d21048c")}{drone.serial_number}{t("from_your_registry_this_cannot_be_undone_its_079c99f")}</p>
          {error && <p className="error" role="alert">{error}</p>}
          <div className="dialog-actions"><button className="secondary" disabled={busy} onClick={onClose} autoFocus>{t("keep_drone_30baaec")}</button><button className="danger" disabled={busy} onClick={remove}>{busy ? t("removing_579d7e7") : t("remove_aircraft_8e1c4a7")}</button></div>
        </>
      ) : (
        <>
          <p className="detail-name">{drone.name}</p>
          <dl className="drone-details">
            <div><dt>{t("vendor_d96159f")}</dt><dd>{vendors[drone.vendor] ?? drone.vendor}</dd></div><div><dt>{t("model_68c2cc7")}</dt><dd>{drone.model}</dd></div>
            <div><dt>{t("serial_number_a5349d6")}</dt><dd>{drone.serial_number}</dd></div><div><dt>{t("operational_status_1fdea4e")}</dt><dd><Status value={drone.status} /></dd></div>
            <div><dt>{t("last_telemetry_866b246")}</dt><dd>{date(drone.last_telemetry_at)}</dd></div><div><dt>{t("registered_a844fcf")}</dt><dd>{date(drone.created_at)}</dd></div>
            <div><dt>{t("last_edited_7e2f47e")}</dt><dd>{date(drone.updated_at)}</dd></div>
          </dl>
          <BatteryCycles key={`cycles-${drone.id}`} droneId={drone.id} vendor={drone.vendor} canRecord={canRecordCycles} />
          <ConnectorPanel key={drone.id} droneId={drone.id} canManage={canManage} />
          <div className="dialog-actions">{canManage && <><button className="secondary" onClick={() => onMode('edit')}>{t("edit_drone_1d19a29")}</button><button className="text-button danger-text" onClick={() => onMode('delete')}>{t("remove_drone_23f46c7")}</button></>}<button onClick={onClose}>{t("done_e9b450d")}</button></div>
        </>
      )}
    </Modal>
  );
}
