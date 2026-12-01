import { t } from './locales';
import { useState } from 'react';
import { downloadReport } from './api';
const reports = [
  { id: 'fleet', label: t("fleet_information_de91dfb"), detail: t("registered_aircraft_current_status_telemetry_ee27c52") },
  { id: 'missions', label: t("mission_information_69af0ec"), detail: t("assignments_scheduling_safety_rationale_and__19e3d70") },
  { id: 'maintenance-condition', label: t("maintenance_condition_9fc41ce"), detail: t("current_aircraft_condition_and_counters_not__919f9da") },
  { id: 'maintenance', label: t("maintenance_service_history_d5c75ea"), detail: t("completed_service_records_requires_the_maint_4663a84") },
] as const;
export function Reports(){const [busy,setBusy]=useState(false);const [error,setError]=useState('');async function download(kind:string,format:'csv'|'pdf'){setBusy(true);setError('');try{await downloadReport(kind,format);}catch(e){setError(e instanceof Error?e.message:t("unable_to_download_report_a9de6dd"));}finally{setBusy(false);}}
return <section className="panel" aria-labelledby="reports-title"><h3 id="reports-title">{t("reports_and_exports_503ab08")}</h3><p>{t("export_your_organisation_s_records_reports_a_10275a6")}</p>{error&&<p role="alert" className="error">{error}</p>}<ul className="admin-list">{reports.map(report=><li key={report.id}><div><strong>{report.label}</strong><p>{report.detail}</p></div><button disabled={busy} className="secondary" onClick={()=>download(report.id,'csv')}>{t("csv_3281188")}</button><button disabled={busy} className="secondary" onClick={()=>download(report.id,'pdf')}>{t("pdf_d613d88")}</button></li>)}</ul></section>;
}
