import { t, dateLocale } from './locales';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { apiRequest, type User } from './api';
import { statusLabels, type DroneStatus } from './drones';

interface MissionInput {
  drone_id: string;
  pilot_id: string;
  location: string;
  starts_at: string;
  ends_at: string;
  near_populated_area: boolean;
  safety_rationale: string | null;
  safety_acknowledged: boolean;
}

interface Mission extends MissionInput {
  id: string;
  drone_status: DroneStatus;
  cancelled_at: string | null;
}

interface Option { id: string; name: string; eligible: boolean }
interface Options { drones: Option[]; pilots: Option[] }
interface Page { missions: Mission[]; pagination: { has_more: boolean } }

const pageSize = 20;
const dateFormat = new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'short' });
const timeZone = dateFormat.resolvedOptions().timeZone;
const emptyOptions: Options = { drones: [], pilots: [] };

function localInput(value: string) {
  const date = new Date(value);
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return local.toISOString().slice(0, 23);
}

function timeFromInput(value: string, original?: string) {
  if (original && Date.parse(value) === Date.parse(localInput(original))) return original;
  const date = new Date(value);
  return Number.isNaN(date.valueOf()) ? '' : date.toISOString();
}

function message(error: unknown) {
  return error instanceof Error ? error.message : t("please_try_again_83a6fd7");
}

export function Missions({ user }: { user: User }) {
  const [page, setPage] = useState<Page | null>(null);
  const [options, setOptions] = useState<Options | null>(null);
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [actionError, setActionError] = useState('');
  const [notice, setNotice] = useState('');
  const [editor, setEditor] = useState<Mission | 'new' | null>(null);
  const [cancelling, setCancelling] = useState<Mission | null>(null);
  const [busy, setBusy] = useState(false);
  const editorHeading = useRef<HTMLHeadingElement>(null);
  const cancelHeading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (editor) editorHeading.current?.focus();
    if (cancelling) cancelHeading.current?.focus();
  }, [editor, cancelling]);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setLoadError('');
    Promise.all([
      apiRequest<Page>(`/missions?limit=${pageSize}&offset=${offset}`, { signal: controller.signal }),
      apiRequest<Options>('/missions/assignment-options', { signal: controller.signal }),
    ]).then(([result, assignments]) => {
      if (controller.signal.aborted) return;
      setPage(result);
      setOptions(assignments);
    }).catch(error => {
      if (!controller.signal.aborted) {
        setPage(null);
        setOptions(null);
        setLoadError(message(error));
      }
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [offset, refresh]);

  function updated(text: string) {
    setEditor(null);
    setCancelling(null);
    setNotice(text);
    setRefresh(value => value + 1);
  }

  async function cancelMission() {
    if (!cancelling || busy) return;
    setBusy(true);
    setActionError('');
    try {
      await apiRequest(`/missions/${cancelling.id}/cancel`, { method: 'POST' });
      updated(t("mission_cancelled_5e76559"));
    } catch (error) {
      setActionError(message(error));
    } finally {
      setBusy(false);
    }
  }

  const names = options ?? emptyOptions;
  const droneNames = new Map(names.drones.map(option => [option.id, option.name]));
  const pilotNames = new Map(names.pilots.map(option => [option.id, option.name]));

  return (
    <section className="registry mission-screen" aria-labelledby="missions-heading">
      <div className="registry-heading">
        <div>
          <h3 id="missions-heading">{user.role === 'pilot' ? t("my_missions_a21942d") : t("missions_323ea30")}</h3>
          <p>{t("schedule_flights_and_review_current_and_past_030f156")}{timeZone}{t("text_3a52ce7")}</p>
        </div>
        <div className="registry-actions">
          <button className="secondary" disabled={loading || busy || Boolean(editor || cancelling)}
            onClick={() => setRefresh(value => value + 1)}>{t("refresh_56e3bad")}</button>
          {!editor && !cancelling && <button disabled={loading || !options}
            onClick={() => { setNotice(''); setEditor('new'); }}>{t("schedule_mission_491a530")}</button>}
        </div>
      </div>
      {notice && <p className="success" role="status">{notice}</p>}
      {editor && options && (
        <MissionForm headingRef={editorHeading} user={user} options={options} mission={editor === 'new' ? undefined : editor}
          onClose={() => setEditor(null)} onSave={() => {
            if (editor === 'new') setOffset(0);
            updated(editor === 'new' ? t("mission_scheduled_b1f82d7") : t("mission_updated_b2f711a"));
          }} />
      )}
      {cancelling && (
        <section className="panel mission-editor" aria-labelledby="cancel-mission-title">
          <h4 id="cancel-mission-title" ref={cancelHeading} tabIndex={-1}>{t("cancel_mission_at_6d546fe")}{cancelling.location}{t("text_5bab61e")}</h4>
          <p>{t("the_aircraft_and_pilot_will_be_free_to_book__3a462b7")}</p>
          {actionError && <p className="error" role="alert">{actionError}</p>}
          <div className="row-actions">
            <button className="danger" disabled={busy} onClick={cancelMission}>{busy ? t("cancelling_cee1848") : t("confirm_cancellation_90977a5")}</button>
            <button className="secondary" disabled={busy} onClick={() => setCancelling(null)}>{t("keep_mission_df24c35")}</button>
          </div>
        </section>
      )}
      {loading ? <p role="status">{t("loading_missions_c120ea8")}</p> :
        loadError ? <p role="alert" className="error">{loadError}</p> :
        page && <div className="registry-content">
          {page.missions.length === 0 ? <p className="registry-state">{t("no_missions_to_show_2e9d115")}</p> :
            <div className="mission-table-wrap" tabIndex={0} role="region" aria-label={t("mission_schedule_b808cea")}>
              <table className="mission-table">
                <thead><tr><th scope="col">{t("location_and_time_df785be")}</th><th scope="col">{t("aircraft_8be95cf")}</th>
                  <th scope="col">{t("pilot_3c76967")}</th><th scope="col">{t("mission_status_be58e48")}</th><th scope="col">{t("actions_c3cd636")}</th></tr></thead>
                <tbody>{page.missions.map(mission => (
                  <tr key={mission.id}>
                    <th scope="row">
                      {mission.location}
                      <span>{dateFormat.formatRange(new Date(mission.starts_at), new Date(mission.ends_at))}</span>
                      {mission.near_populated_area && <span>{t("near_a_populated_area_58888a2")}</span>}
                    </th>
                    <td>{droneNames.get(mission.drone_id) ?? mission.drone_id}
                      <span className={`status-badge status-${mission.drone_status}`}>{statusLabels[mission.drone_status]}</span>
                    </td>
                    <td>{pilotNames.get(mission.pilot_id) ?? mission.pilot_id}</td>
                    <td>{mission.cancelled_at ? t("cancelled_a1bf92e") : Date.parse(mission.ends_at) <= Date.now() ? t("past_405c12f") :
                      Date.parse(mission.starts_at) <= Date.now() ? t("in_progress_b6bd42e") : t("scheduled_1cd1bda")}</td>
                    <td>{!mission.cancelled_at && <div className="row-actions">
                      <button className="text-button" disabled={Boolean(editor || cancelling)}
                        aria-label={t("edit_mission_at",{location:mission.location})}
                        onClick={() => { setNotice(''); setEditor(mission); }}>{t("edit_5301648")}</button>
                      <button className="text-button danger-text" disabled={Boolean(editor || cancelling)}
                        aria-label={t("cancel_mission_at",{location:mission.location})}
                        onClick={() => { setNotice(''); setActionError(''); setCancelling(mission); }}>{t("cancel_77dfd21")}</button>
                    </div>}</td>
                  </tr>
                ))}</tbody>
              </table>
            </div>}
          {(offset > 0 || page.pagination.has_more) && <nav className="mission-pagination" aria-label={t("mission_pages_1dd252d")}>
            <button className="secondary" disabled={offset === 0 || Boolean(editor || cancelling)}
              onClick={() => setOffset(value => value - pageSize)}>{t("previous_50f9428")}</button>
            <span>{t("page_108d9ea")}{offset / pageSize + 1}</span>
            <button className="secondary" disabled={!page.pagination.has_more || Boolean(editor || cancelling)}
              onClick={() => setOffset(value => value + pageSize)}>{t("next_bc98198")}</button>
          </nav>}
        </div>}
    </section>
  );
}

function MissionForm({ headingRef, user, options, mission, onClose, onSave }: {
  headingRef: React.Ref<HTMLHeadingElement>;
  user: User; options: Options; mission?: Mission; onClose: () => void; onSave: () => void;
}) {
  const [flagged, setFlagged] = useState(mission?.near_populated_area ?? false);
  const formRef = useRef<HTMLFormElement>(null);
  const [alternatives, setAlternatives] = useState<Option[] | null>(null);
  const [suggestionNote, setSuggestionNote] = useState('');
  async function suggest() {
    if (!formRef.current || busy) return;
    setError(''); setAlternatives(null); setSuggestionNote('');
    const fields = new FormData(formRef.current);
    const starts = timeFromInput(String(fields.get('starts_at')), mission?.starts_at);
    const ends = timeFromInput(String(fields.get('ends_at')), mission?.ends_at);
    const drone = String(fields.get('drone_id') || mission?.drone_id || '');
    const pilot = user.role === 'pilot' ? user.id : String(fields.get('pilot_id') || '');
    if (!starts || !ends || !drone || !pilot || Date.parse(starts) >= Date.parse(ends)) {
      setError('Select an aircraft, pilot, and valid time window before finding alternatives.'); return;
    }
    const query = new URLSearchParams({ drone_id: drone, pilot_id: pilot, starts_at: starts, ends_at: ends });
    if (mission) query.set('mission_id', mission.id);
    setBusy(true);
    try {
      const result = await apiRequest<{ drones: Option[]; pilot_available: boolean }>(`/missions/alternatives?${query}`);
      setAlternatives(result.drones);
      setSuggestionNote(result.pilot_available ? 'Suggestions have fresh available status and no open maintenance alerts or overlapping bookings. Manufacturer and model may differ; verify that the aircraft can perform the mission. Availability is checked again when saving.' : 'This pilot is unavailable for the selected time. Choose another pilot or time before changing aircraft.');
    } catch (e) { setError(message(e)); } finally { setBusy(false); }
  }

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const isPilot = user.role === 'pilot';
  const canSchedule = options.drones.some(option => option.eligible) &&
    (isPilot || options.pilots.some(option => option.eligible));

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !canSchedule) return;
    setError('');
    const data = new FormData(event.currentTarget);
    const starts = timeFromInput(String(data.get('starts_at')), mission?.starts_at);
    const ends = timeFromInput(String(data.get('ends_at')), mission?.ends_at);
    if (!starts || !ends || Date.parse(ends) <= Date.parse(starts)) {
      setError(t("the_end_time_must_be_after_the_start_time_50ec09e"));
      return;
    }
    const droneID = data.get('drone_id');
    const pilotID = isPilot ? user.id : data.get('pilot_id');
    if (!droneID || !pilotID) {
      setError(t("select_an_eligible_aircraft_and_pilot_48d2deb"));
      return;
    }
    const body: MissionInput = {
      drone_id: String(droneID),
      pilot_id: String(pilotID),
      location: String(data.get('location')).trim(),
      starts_at: starts,
      ends_at: ends,
      near_populated_area: flagged,
      safety_rationale: flagged ? String(data.get('safety_rationale')).trim() : null,
      safety_acknowledged: flagged && data.has('safety_acknowledged'),
    };
    setBusy(true);
    try {
      await apiRequest(mission ? `/missions/${mission.id}` : '/missions', {
        method: mission ? 'PUT' : 'POST', body,
      });
      onSave();
    } catch (error) {
      setError(message(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form ref={formRef} onChange={() => { setAlternatives(null); setSuggestionNote(''); }} className="panel mission-editor" aria-labelledby="mission-form-title" onSubmit={submit} aria-busy={busy}>
      <h4 id="mission-form-title" ref={headingRef} tabIndex={-1}>{mission ? 'Edit mission' : 'Schedule a mission'}</h4>
      {!canSchedule && <p role="status">{t("scheduling_requires_a_registered_aircraft_th_c40115d")}</p>}
      <fieldset disabled={busy} className="mission-fields">
        <label>{t("aircraft_8be95cf")}<select name="drone_id" required defaultValue={mission?.drone_id ?? ''}>
            <option value="">{t("select_an_aircraft_442c13e")}</option>
            {options.drones.map(option => <option key={option.id} value={option.id} disabled={!option.eligible}>
              {option.name}{option.eligible ? '' : t("grounded_9660058")}
            </option>)}
          </select>
        </label>
        {isPilot ? <label>{t("pilot_3c76967")}<input value={user.name} readOnly /></label> :
          <label>{t("pilot_3c76967")}<select name="pilot_id" required defaultValue={mission?.pilot_id ?? ''}>
              <option value="">{t("select_a_pilot_e9dc865")}</option>
              {options.pilots.map(option => <option key={option.id} value={option.id} disabled={!option.eligible}>
                {option.name}{option.eligible ? '' : t("ineligible_906a39d")}
              </option>)}
            </select>
          </label>}
        <label className="mission-wide">{t("location_d219c68")}<input name="location" required maxLength={500} defaultValue={mission?.location} />
        </label>
        <label>{t("start_time_88d8206")}<input name="starts_at" type="datetime-local" step="0.001" required defaultValue={mission && localInput(mission.starts_at)} />
        </label>
        <label>{t("end_time_cd7800d")}<input name="ends_at" type="datetime-local" step="0.001" required defaultValue={mission && localInput(mission.ends_at)} />
        </label>
        <label className="mission-wide mission-checkbox">
          <input type="checkbox" checked={flagged} onChange={event => setFlagged(event.target.checked)} />{t("near_a_populated_area_58888a2")}</label>
        {flagged && <>
          <label className="mission-wide">{t("safety_rationale_2abc350")}<textarea name="safety_rationale" required maxLength={2000} rows={3} defaultValue={mission?.safety_rationale ?? ''} />
          </label>
          <label className="mission-wide mission-checkbox">
            <input name="safety_acknowledged" type="checkbox" required defaultChecked={mission?.safety_acknowledged} />{t("i_acknowledge_the_safety_requirements_for_op_80749e3")}</label>
        </>}
      </fieldset>
      <button type="button" className="secondary" disabled={busy} onClick={() => void suggest()}>Find alternate aircraft</button>
      {suggestionNote && <p role="status">{suggestionNote}</p>}
      {alternatives && <ul>{alternatives.map(option => <li key={option.id}><button type="button" className="text-button" disabled={busy} onClick={() => {
        const select = formRef.current?.elements.namedItem('drone_id') as HTMLSelectElement | null;
        if (select) select.value = option.id;
        setAlternatives(null); setSuggestionNote(`Selected ${option.name}. Save the mission to confirm the booking.`);
      }}>{option.name}</button></li>)}</ul>}
      {alternatives?.length === 0 && <p>No matching alternate aircraft are available.</p>}
      {error && <p className="error" role="alert">{error}</p>}
      <div className="row-actions">
        <button type="submit" disabled={busy || !canSchedule}>{busy ? t("saving_56a2285") : mission ? t("save_changes_179359b") : t("schedule_mission_491a530")}</button>
        <button className="secondary" type="button" disabled={busy} onClick={onClose}>{t("close_form_56adc80")}</button>
      </div>
    </form>
  );
}
