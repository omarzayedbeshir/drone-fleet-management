import { t, language, setLanguage } from './locales';
import { useEffect, useState, type FormEvent } from 'react';
import { OrganisationAdmin, UserAdmin, InvitationForm } from './Administration';
import { Reports } from './Reports';
import { AuditHistory } from './AuditHistory';
import { DroneRegistry } from './DroneRegistry';
import { FleetQA } from './FleetQA';
import { FlightSummary } from './FlightSummary';
import { Missions } from './Missions';
import { Maintenance } from './Maintenance';
import { AUTH_ACTIVITY_EVENT, AUTH_EXPIRED_EVENT, ApiError, request, type Role, type User } from './api';

const roles: Record<Role, { label: string; description: string; areas: string[] }> = {
  system_administrator: {
    label: t("system_administrator_010a53d"), description: t("manage_platform_access_across_organisations_5c09ea0"),
    areas: [t("organisation_administration_837ccdc")],
  },
  fleet_manager: {
    label: t("fleet_manager_67f58c0"), description: t("coordinate_your_organisation_s_fleet_and_tea_27072b9"),
    areas: [t("fleet_overview_a0a541a"), t("mission_scheduling_a1b692f"), t("maintenance_history_4fc1945"), t("team_management_8879d50")],
  },
  pilot: {
    label: t("pilot_3c76967"), description: t("review_your_fleet_and_prepare_for_assigned_m_7c38742"),
    areas: [t("fleet_overview_a0a541a"), t("mission_assignments_c1ab641"), t("technical_issue_reporting_6f142d2")],
  },
  maintenance_technician: {
    label: t("maintenance_technician_2bf38dd"), description: t("keep_your_organisation_s_aircraft_ready_for__daafb7a"),
    areas: [t("maintenance_alerts_f0a21d4"), t("service_history_1eadda5"), t("technical_issues_acc5f06")],
  },
};

function message(error: unknown) { return error instanceof Error ? error.message : t("please_try_again_83a6fd7"); }

export function App() {
  const [invitation, setInvitation] = useState(() => new URLSearchParams(window.location.hash.slice(1)).get('invite'));
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [initialError, setInitialError] = useState('');
  const [notice, setNotice] = useState('');
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setInitialError('');
    request<{ user: User }>('me')
      .then(data => { if (active) setUser(data.user); })
      .catch(error => {
        if (!active) return;
        setUser(null);
        if (!(error instanceof ApiError && error.status === 401)) setInitialError(message(error));
      })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [retry]);

  // No background polling: it would keep an idle server session alive.
  useEffect(() => {
    if (!user) return;
    let timer: number;
    function resetTimer() {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        setUser(null);
        setNotice(t("your_session_has_expired_sign_in_again_db9630e"));
      }, 30 * 60 * 1000);
    }
    resetTimer();
    window.addEventListener(AUTH_ACTIVITY_EVENT, resetTimer);
    return () => { window.clearTimeout(timer); window.removeEventListener(AUTH_ACTIVITY_EVENT, resetTimer); };
  }, [user]);

  useEffect(() => {
    const expired = () => { setUser(null); setNotice(t("your_session_has_expired_sign_in_again_db9630e")); };
    window.addEventListener(AUTH_EXPIRED_EVENT, expired);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, expired);
  }, []);

  function signedOut(text: string) { setUser(null); setNotice(text); }

  return (
    <main className={user ? 'app-main' : 'login-main'}>
      <header className="app-header">
        <div className="brand"><span className="brand-mark" aria-hidden="true">{t("a_86f7e43")}<span>{t("text_a979ef1")}</span></span><h1>{t("aerosync_0dc2c0e")}</h1></div>
        <span className="header-label">{t("fleet_operations_5b19322")}</span>
        <span className="header-context">{user ? roles[user.role].label : t("workspace_access_9973694")}</span>
        <LanguageSwitch />
      </header>
      {invitation ? <InvitationForm token={invitation} done={() => { window.history.replaceState(null, '', window.location.pathname + window.location.search); setInvitation(null); setRetry(value => value + 1); }} /> : loading ? <p role="status">{t("checking_your_session_81e98cb")}</p> : initialError ? (
        <section className="panel" aria-label={t("connection_problem_15f9f19")}>
          <p role="alert" className="error">{initialError}</p>
          <button onClick={() => setRetry(value => value + 1)}>{t("retry_connection_a351235")}</button>
        </section>
      ) : user ? <Workspace user={user} signedOut={signedOut} /> : (
        <Login notice={notice} signedIn={value => { setUser(value); setNotice(''); }} />
      )}
    </main>
  );
}

export function LanguageSwitch() {
  const next = language() === 'ar' ? 'en' : 'ar';
  return <button type="button" className="secondary language-switch" lang={next} onClick={() => setLanguage(next)}>{next === 'ar' ? 'العربية' : 'English'}</button>;
}

function Login({ notice, signedIn }: { notice: string; signedIn: (user: User) => void }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true); setError('');
    try {
      const data = await request<{ user: User }>('login', { email, password });
      setPassword(''); signedIn(data.user);
    } catch (error) { setError(message(error)); setPassword(''); }
    finally { setBusy(false); }
  }

  return (
    <section className="panel auth-panel" aria-labelledby="signin-title">
      <p className="eyebrow">{t("aerosync_access_a464346")}</p>
      <h2 id="signin-title">{t("sign_in_to_your_workspace_a0f719a")}</h2>
      <p>{t("use_the_account_provided_by_your_administrat_5073dc5")}</p>
      {notice && <p role="status">{notice}</p>}
      <form onSubmit={submit} aria-busy={busy}>
        <label htmlFor="email">{t("email_address_c94d317")}</label>
        <input id="email" type="email" autoComplete="username" required maxLength={254}
          value={email} onChange={event => setEmail(event.target.value)} disabled={busy} />
        <label htmlFor="password">{t("password_8be3c94")}</label>
        <input id="password" type="password" autoComplete="current-password" required
          value={password} onChange={event => setPassword(event.target.value)} disabled={busy} />
        {error && <p role="alert" className="error">{error}</p>}
        <button type="submit" disabled={busy}>{busy ? t("signing_in_c66b2ad") : t("sign_in_ada2e9e")}</button>
      </form>
    </section>
  );
}

function Workspace({ user, signedOut }: { user: User; signedOut: (text: string) => void }) {
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const role = roles[user.role];
  const [area, setArea] = useState<'fleet' | 'missions' | 'audit' | 'summary' | 'qa' | 'maintenance' | 'organisations' | 'users' | 'reports'>('fleet');
  const administrator = user.role === 'system_administrator';
  const canReviewAudit = administrator || user.role === 'fleet_manager';
  const canSchedule = user.role === 'fleet_manager' || user.role === 'pilot';

  async function logout() {
    setBusy(true); setError('');
    try { await request<void>('logout', {}); signedOut(t("you_have_signed_out_924a0bc")); }
    catch (error) { setError(message(error)); }
    finally { setBusy(false); }
  }

  return (
    <section className="workspace" aria-labelledby="workspace-title">
      <div className="workspace-heading">
        <div>
          <h2 id="workspace-title">{t("welcome_a2513b6")}{user.name}</h2>
          <p className="account">{user.email}</p>
        </div>
        <div className="account-actions">
          <button className="text-button" aria-expanded={showPassword} aria-controls="password-panel"
            onClick={() => setShowPassword(value => !value)}>{showPassword ? t("cancel_password_change_1bb7ce6") : t("change_password_8c68429")}</button>
          <button className="secondary" onClick={logout} disabled={busy}>{busy ? t("signing_out_3ca85ca") : t("sign_out_dc1649a")}</button>
        </div>
      </div>
      {error && <p role="alert" className="error">{error}</p>}
      {showPassword && <PasswordForm signedOut={signedOut} />}
      <nav className="workspace-nav" aria-label={t("operations_a1fdaa6")}>
        <button className="secondary" aria-current={area === 'fleet' ? 'page' : undefined} onClick={() => setArea('fleet')}>{administrator ? t("overview_0efc2e6") : user.role === 'maintenance_technician' ? t("aircraft_condition_4205739") : t("fleet_e199151")}</button>
        {administrator && <button className="secondary" aria-current={area === 'organisations' ? 'page' : undefined} onClick={() => setArea('organisations')}>{t("organisation_administration_837ccdc")}</button>}
        {user.role === 'fleet_manager' && <button className="secondary" aria-current={area === 'users' ? 'page' : undefined} onClick={() => setArea('users')}>{t("user_administration_738d7ad")}</button>}
        {user.role === 'fleet_manager' && <button className="secondary" aria-current={area === 'reports' ? 'page' : undefined} onClick={() => setArea('reports')}>{t("reports_88bc3fe")}</button>}
        {!administrator && <button className="secondary" aria-current={area === 'maintenance' ? 'page' : undefined} onClick={() => setArea('maintenance')}>{t("maintenance_alerts_f0a21d4")}</button>}
        {canSchedule && <button className="secondary" aria-current={area === 'missions' ? 'page' : undefined} onClick={() => setArea('missions')}>{t("missions_323ea30")}</button>}
        {user.role === 'fleet_manager' && <button className="secondary" aria-current={area === 'summary' ? 'page' : undefined} onClick={() => setArea('summary')}>{t("flight_summary_af9e3a4")}</button>}
        {user.role === 'fleet_manager' && <button className="secondary" aria-current={area === 'qa' ? 'page' : undefined} onClick={() => setArea('qa')}>{t("fleet_q_a_0e7baae")}</button>}
        {canReviewAudit && <button className="secondary" aria-current={area === 'audit' ? 'page' : undefined} onClick={() => setArea('audit')}>{t("audit_history_5714d2e")}</button>}
      </nav>
      {administrator && area === 'organisations' ? <OrganisationAdmin key={user.id} /> :
      user.role === 'fleet_manager' && area === 'users' ? <UserAdmin key={user.id} user={user} /> :
      user.role === 'fleet_manager' && area === 'reports' ? <Reports /> :
      !administrator && area === 'maintenance' ? <Maintenance key={user.id} user={user} /> :
      user.role === 'fleet_manager' && area === 'qa' ? <FleetQA key={user.id} /> :
      user.role === 'fleet_manager' && area === 'summary' ? <FlightSummary key={user.id} /> :
      canReviewAudit && area === 'audit' ? <AuditHistory key={user.id} administrator={administrator} /> : administrator ? <>
        <h3>{t("your_workspace_68d409a")}</h3>
        <p>{t("use_organisation_administration_to_manage_pl_0c7c684")}</p>
      </> : canSchedule && area === 'missions' ? <Missions key={user.id} user={user} /> : <DroneRegistry canManage={user.role === 'fleet_manager'} canRecordCycles={user.role === 'fleet_manager' || user.role === 'maintenance_technician'} />}
      <footer className="workspace-footer"><span>{t("aerosync_fleet_management_001b8ee")}</span><span>{t("sessions_expire_after_30_minutes_of_inactivi_bd75f45")}</span></footer>
    </section>
  );
}

function PasswordForm({ signedOut }: { signedOut: (text: string) => void }) {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    if (next !== confirmation) { setError(t("new_passwords_do_not_match_90ab8be")); return; }
    const length = new TextEncoder().encode(next).length;
    if (length < 12 || length > 72) { setError(t("password_must_be_between_12_and_72_bytes_f6c9959")); return; }
    setBusy(true); setError('');
    try {
      await request<void>('password', { current_password: current, new_password: next });
      signedOut(t("password_changed_all_sessions_were_signed_ou_f4b3d87"));
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        signedOut(t("your_session_has_expired_sign_in_again_db9630e"));
      } else { setError(message(error)); }
    } finally { setBusy(false); }
  }

  return (
    <form id="password-panel" className="password-form" onSubmit={submit} aria-busy={busy}>
      <h3>{t("change_your_password_88dee35")}</h3>
      <p id="password-help">{t("use_12_72_bytes_at_least_12_characters_for_a_0c160c6")}</p>
      <label htmlFor="current-password">{t("current_password_19dff4d")}</label>
      <input id="current-password" type="password" autoComplete="current-password" required disabled={busy}
        value={current} onChange={event => setCurrent(event.target.value)} />
      <label htmlFor="new-password">{t("new_password_d850ee1")}</label>
      <input id="new-password" type="password" autoComplete="new-password" required aria-describedby="password-help" disabled={busy}
        value={next} onChange={event => setNext(event.target.value)} />
      <label htmlFor="confirm-password">{t("confirm_new_password_f85039f")}</label>
      <input id="confirm-password" type="password" autoComplete="new-password" required disabled={busy}
        value={confirmation} onChange={event => setConfirmation(event.target.value)} />
      {error && <p role="alert" className="error">{error}</p>}
      <button type="submit" disabled={busy}>{busy ? t("updating_password_a5df73b") : t("update_password_350c355")}</button>
    </form>
  );
}
