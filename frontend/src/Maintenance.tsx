import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { apiRequest } from './api';

type Alert = {
  id: string; drone_id: string; title: string; description: string;
  severity: 'warning'|'critical'|'emergency'; status: 'open'|'acknowledged'|'resolved';
  escalation_level: number; created_at: string; acknowledged_at: string|null;
};
type Retirement = {
  id: string; drone_id: string; battery_serial: string; cycles_at_retirement: number;
  rated_cycles: number|null; reason: string; retired_at: string; retired_by: string;
};
export function Maintenance() {
  const [alerts,setAlerts]=useState<Alert[]>([]);
  const [error,setError]=useState('');
  const [notice,setNotice]=useState('');
  const [busy,setBusy]=useState('');
  const [droneID,setDroneID]=useState('');
  const [serial,setSerial]=useState('');
  const [reason,setReason]=useState('');
  const [history,setHistory]=useState<Retirement[]>([]);
  const load=useCallback(async()=>{
    try { const data=await apiRequest<{alerts:Alert[]}>('/maintenance/alerts');setAlerts(data.alerts);setError(''); }
    catch(e){setError(e instanceof Error?e.message:'Could not load maintenance alerts.');}
  },[]);
  useEffect(()=>{void load();},[load]);
  async function acknowledge(id:string){
    setBusy(id);setError('');setNotice('');
    try { await apiRequest(`/maintenance/alerts/${encodeURIComponent(id)}/acknowledge`,{method:'POST',body:{}});setNotice('Alert acknowledged.');await load(); }
    catch(e){setError(e instanceof Error?e.message:'Could not acknowledge alert.');}
    finally{setBusy('');}
  }
  async function retire(event:FormEvent<HTMLFormElement>){
    event.preventDefault();setBusy('retire');setError('');setNotice('');
    try{
      await apiRequest(`/drones/${encodeURIComponent(droneID.trim())}/battery-retirements`,{method:'POST',body:{battery_serial:serial.trim(),reason:reason.trim()}});
      setNotice('Battery retirement recorded.');setSerial('');setReason('');
      const data=await apiRequest<{retirements:Retirement[]}>(`/drones/${encodeURIComponent(droneID.trim())}/battery-retirements`);setHistory(data.retirements);
    }catch(e){setError(e instanceof Error?e.message:'Could not record battery retirement.');}
    finally{setBusy('');}
  }
  async function loadHistory(){
    setError('');try{const data=await apiRequest<{retirements:Retirement[]}>(`/drones/${encodeURIComponent(droneID.trim())}/battery-retirements`);setHistory(data.retirements);}
    catch(e){setError(e instanceof Error?e.message:'Could not load retirement history.');}
  }
  return <section className="registry" aria-labelledby="maintenance-title">
    <div className="registry-heading"><div><p className="eyebrow">Operations / Maintenance</p><h3 id="maintenance-title">Maintenance and alerts</h3><p>Acknowledge critical alerts and keep a permanent record of retired batteries.</p></div><button className="secondary" onClick={()=>void load()}>Refresh alerts</button></div>
    {error&&<p className="error" role="alert">{error}</p>}{notice&&<p className="success" role="status">{notice}</p>}
    <section className="connector-panel"><h4>Maintenance alerts</h4>
      {alerts.length===0?<p>No maintenance alerts have been recorded.</p>:<div className="table-scroll"><table><thead><tr><th>Alert</th><th>Severity</th><th>Status</th><th>Escalation</th><th>Created</th><th>Action</th></tr></thead><tbody>
      {alerts.map(a=><tr key={a.id}><td><strong>{a.title}</strong><small>{a.description}<br/>Drone: {a.drone_id}</small></td><td>{a.severity}</td><td>{a.status}</td><td>{a.escalation_level}</td><td>{new Date(a.created_at).toLocaleString()}</td><td>{a.status==='open'?<button className="secondary" disabled={busy===a.id} onClick={()=>void acknowledge(a.id)}>{busy===a.id?'Saving…':'Acknowledge'}</button>:'—'}</td></tr>)}
      </tbody></table></div>}
      <p className="map-notice">Acknowledging an alert does not resolve it or mark its notification as read. Critical and emergency alerts escalate automatically while unacknowledged.</p>
    </section>
    <section className="connector-panel"><h4>Battery retirement</h4>
      <form onSubmit={retire}>
        <label htmlFor="retire-drone">Drone ID</label><input id="retire-drone" value={droneID} onChange={e=>setDroneID(e.target.value)} required placeholder="Paste the drone UUID"/>
        <label htmlFor="battery-serial">Battery serial number</label><input id="battery-serial" value={serial} onChange={e=>setSerial(e.target.value)} required maxLength={200}/>
        <label htmlFor="retirement-reason">Retirement reason</label><textarea id="retirement-reason" value={reason} onChange={e=>setReason(e.target.value)} required minLength={5} maxLength={1000}/>
        <div className="dialog-actions"><button disabled={busy==='retire'}>{busy==='retire'?'Recording…':'Retire battery'}</button><button type="button" className="secondary" onClick={()=>void loadHistory()} disabled={!droneID.trim()}>View retirement history</button></div>
      </form>
      {history.length>0&&<div className="table-scroll"><table><thead><tr><th>Battery</th><th>Cycles</th><th>Rated cycles</th><th>Reason</th><th>Retired</th></tr></thead><tbody>{history.map(v=><tr key={v.id}><td>{v.battery_serial}</td><td>{v.cycles_at_retirement}</td><td>{v.rated_cycles??'Unknown'}</td><td>{v.reason}</td><td>{new Date(v.retired_at).toLocaleString()}</td></tr>)}</tbody></table></div>}
    </section>
  </section>;
}
