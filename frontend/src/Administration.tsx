import { t } from './locales';
import { useEffect, useState, type FormEvent } from 'react';
import { apiRequest, type Role, type User } from './api';

type Organisation = { id: string; name: string };
type Account = { id: string; name: string; email: string; role: Role; is_active: boolean };
type Invitation = { account: Account; invitation_token: string; email_sent: boolean };
const tenantRoles: Role[] = ['fleet_manager', 'pilot', 'maintenance_technician'];
const roleNames: Record<Role, string> = { system_administrator: t("system_administrator_010a53d"), fleet_manager: t("fleet_manager_67f58c0"), pilot: t("pilot_3c76967"), maintenance_technician: t("maintenance_technician_2bf38dd") };
function message(error: unknown) { return error instanceof Error ? error.message : t("please_try_again_83a6fd7"); }
function InvitationNotice({ invitation }: { invitation: Invitation | null }) {
  if (!invitation) return null;
  return <section className="panel" aria-label={t("account_invitation_4b138fc")}>
    <p role="status">{invitation.email_sent ? t("invitation_email_sent") : t("account_created_send_this_single_use_invitat_07f3fd7")}</p>
    <label htmlFor="invitation-link">{t("invitation_link_f22c12c")}</label>
    <input id="invitation-link" readOnly value={`${window.location.origin}${window.location.pathname}#invite=${invitation.invitation_token}`} onFocus={event => event.currentTarget.select()} />
    <p>{t("do_not_post_the_link_in_a_public_channel_it__05f50ee")}</p>
  </section>;
}
export function OrganisationAdmin() {
  const [items, setItems] = useState<Organisation[]>([]);
  const [name, setName] = useState(''); const [manager, setManager] = useState(''); const [email, setEmail] = useState('');
  const [invitation, setInvitation] = useState<Invitation | null>(null);
  const [error, setError] = useState(''); const [busy, setBusy] = useState(false);
  async function refresh() { setItems(await apiRequest<Organisation[]>('/organisations')); }
  useEffect(() => { refresh().catch(e => setError(message(e))); }, []);
  async function create(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError(''); setInvitation(null);
    try { const result = await apiRequest<{ organisation: Organisation; invitation: Invitation }>('/organisations', {method:'POST',body:{name,manager:{name:manager,email,role:'fleet_manager'}}}); setInvitation(result.invitation); setName('');setManager('');setEmail(''); await refresh(); }
    catch (e) { setError(message(e)); } finally { setBusy(false); }
  }
  async function remove(item: Organisation) {
    if (!window.confirm(t("delete_organisation_confirm",{name:item.name}))) return;
    setBusy(true);setError('');setInvitation(null);try { await apiRequest<void>(`/organisations/${item.id}`,{method:'DELETE'});await refresh(); } catch(e){setError(message(e));}finally{setBusy(false);}
  }
  return <section className="panel" aria-labelledby="org-admin-title">
    <h3 id="org-admin-title">{t("organisation_administration_837ccdc")}</h3>
    <p>{t("create_an_organisation_and_invite_its_first__fee22f3")}</p>
    <form onSubmit={create}>
      <label htmlFor="org-name">{t("organisation_name_6cf6d65")}</label><input id="org-name" required maxLength={200} value={name} onChange={e=>setName(e.target.value)} />
      <label htmlFor="manager-name">{t("fleet_manager_name_e1b051a")}</label><input id="manager-name" required maxLength={200} value={manager} onChange={e=>setManager(e.target.value)} />
      <label htmlFor="manager-email">{t("fleet_manager_email_25695ef")}</label><input id="manager-email" required type="email" maxLength={254} value={email} onChange={e=>setEmail(e.target.value)} />
      <button disabled={busy} type="submit">{t("create_organisation_1172faf")}</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}<InvitationNotice invitation={invitation}/>
    <h4>{t("existing_organisations_4114b57")}</h4>
    <button type="button" className="secondary" disabled={busy} onClick={()=>refresh().catch(e=>setError(message(e)))}>{t("refresh_list_7fe6bbe")}</button>
    <ul className="admin-list">{items.map(item=><li key={item.id}><span>{item.name}</span><button className="secondary" disabled={busy} onClick={()=>remove(item)}>{t("delete_organisation_6708547")}</button></li>)}</ul>
  </section>;
}
export function UserAdmin({ user }: { user: User }) {
  const [items,setItems]=useState<Account[]>([]); const [name,setName]=useState(''); const [email,setEmail]=useState(''); const [role,setRole]=useState<Role>('pilot');
  const [roleDrafts,setRoleDrafts]=useState<Record<string,Role>>({});
  const [error,setError]=useState('');const [busy,setBusy]=useState(false);const [invitation,setInvitation]=useState<Invitation|null>(null);
  async function refresh(){setItems(await apiRequest<Account[]>('/users'));}
  useEffect(()=>{refresh().catch(e=>setError(message(e)));},[]);
  async function create(event:FormEvent){event.preventDefault();setBusy(true);setError('');setInvitation(null);try{setInvitation(await apiRequest<Invitation>('/users',{method:'POST',body:{name,email,role}}));setName('');setEmail('');await refresh();}catch(e){setError(message(e));}finally{setBusy(false);}}
  async function change(item:Account,body:{role?:Role;is_active?:boolean}){if(body.is_active===false&&!window.confirm(t("deactivate_account_confirm",{name:item.name})))return;setBusy(true);setError('');try{await apiRequest<Account>(`/users/${item.id}`,{method:'PATCH',body});await refresh();}catch(e){setError(message(e));}finally{setBusy(false);}}
  async function saveRole(item:Account){const nextRole=roleDrafts[item.id];if(!nextRole||nextRole===item.role)return;setBusy(true);setError('');try{await apiRequest<Account>(`/users/${item.id}`,{method:'PATCH',body:{role:nextRole}});setRoleDrafts(current=>{const next={...current};delete next[item.id];return next;});await refresh();}catch(e){setError(message(e));}finally{setBusy(false);}}
  return <section className="panel" aria-labelledby="user-admin-title"><h3 id="user-admin-title">{t("user_administration_738d7ad")}</h3><p>{t("invite_team_members_and_manage_their_access__d0e3770")}</p>
    <form onSubmit={create}><label htmlFor="account-name">{t("name_709a232")}</label><input id="account-name" required maxLength={200} value={name} onChange={e=>setName(e.target.value)}/>
      <label htmlFor="account-email">{t("email_address_c94d317")}</label><input id="account-email" required type="email" maxLength={254} value={email} onChange={e=>setEmail(e.target.value)}/>
      <label htmlFor="account-role">{t("role_c3f104d")}</label><select id="account-role" value={role} onChange={e=>setRole(e.target.value as Role)}>{tenantRoles.map(r=><option key={r} value={r}>{roleNames[r]}</option>)}</select><button type="submit" disabled={busy}>{t("create_invitation_7635958")}</button></form>
    {error&&<p role="alert" className="error">{error}</p>}<InvitationNotice invitation={invitation}/>
    <h4>{t("organisation_users_f4bdaf8")}</h4><button className="secondary" disabled={busy} onClick={()=>refresh().catch(e=>setError(message(e)))}>{t("refresh_list_7fe6bbe")}</button>
    <ul className="admin-list">{items.map(item=>{const selectedRole=roleDrafts[item.id]??item.role;const roleChanged=selectedRole!==item.role;return <li key={item.id}><div><strong>{item.name}</strong><p>{item.email}{t("text_d3dacf8")}{item.is_active?t("active_a733b80"):t("inactive_invitation_pending_33ee9b5")}</p></div><div className="admin-user-controls"><label>{t("role_for_name",{name:item.name})}<select value={selectedRole} disabled={busy||item.id===user.id} onChange={e=>setRoleDrafts(current=>({...current,[item.id]:e.target.value as Role}))}>{tenantRoles.map(r=><option key={r} value={r}>{roleNames[r]}</option>)}</select></label>{roleChanged?<button type="button" disabled={busy} onClick={()=>void saveRole(item)}>{t("save_button_72bf1a")}</button>:<span aria-hidden="true" className="admin-user-save-placeholder"/>}<button className="secondary" disabled={busy||item.id===user.id} onClick={()=>change(item,{is_active:false})}>{t("deactivate_revoke_invitation_622c3b5")}</button></div></li>;})}</ul>
  </section>;
}
export function InvitationForm({ token, done }: {token:string;done:()=>void}) {
  const [password,setPassword]=useState('');const [confirm,setConfirm]=useState('');const [error,setError]=useState('');const [busy,setBusy]=useState(false);
  async function submit(e:FormEvent){e.preventDefault();if(password!==confirm){setError(t("passwords_do_not_match_f7c3cd4"));return;}setBusy(true);setError('');try{await apiRequest<void>('/auth/invitation',{method:'POST',body:{token,password}});done();}catch(err){setError(message(err));}finally{setBusy(false);}}
  return <section className="panel auth-panel"><h2>{t("accept_account_invitation_9695814")}</h2><p>{t("set_your_password_to_activate_your_account_u_ded2651")}</p><form onSubmit={submit}><label htmlFor="invite-password">{t("new_password_d850ee1")}</label><input id="invite-password" autoComplete="new-password" type="password" required minLength={12} value={password} onChange={e=>setPassword(e.target.value)}/><label htmlFor="invite-confirm">{t("confirm_password_4a7c565")}</label><input id="invite-confirm" autoComplete="new-password" type="password" required value={confirm} onChange={e=>setConfirm(e.target.value)}/>{error&&<p role="alert" className="error">{error}</p>}<button disabled={busy} type="submit">{t("activate_account_b918656")}</button></form><button className="secondary" onClick={done}>{t("return_to_sign_in_58ee3a9")}</button></section>;
}
