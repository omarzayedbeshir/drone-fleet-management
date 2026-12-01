import { t, language } from './locales';
import { useState } from 'react';
import { apiRequest, downloadReport } from './api';
const reports = [
  { id: 'fleet', label: t("fleet_information_de91dfb"), detail: t("registered_aircraft_current_status_telemetry_ee27c52") },
  { id: 'missions', label: t("mission_information_69af0ec"), detail: t("assignments_scheduling_safety_rationale_and__19e3d70") },
  { id: 'maintenance-condition', label: t("maintenance_condition_9fc41ce"), detail: t("current_aircraft_condition_and_counters_not__919f9da") },
  { id: 'maintenance', label: t("maintenance_service_history_d5c75ea"), detail: t("report_service_detail") },
  { id: 'alerts', label: t("report_alerts"), detail: t("report_alerts_detail") },
  { id: 'battery-retirements', label: t("report_retirements"), detail: t("report_retirements_detail") },
] as const;
interface ReportTable { title: string; headers: string[]; rows: string[][] }

// Build the print document using text nodes (never interpolate report data into HTML).
export function populatePrintDocument(doc: Document, report: ReportTable, locale: string) {
  doc.documentElement.lang = locale;
  doc.documentElement.dir = locale === 'ar' ? 'rtl' : 'ltr';
  doc.title = report.title;
  const style = doc.createElement('style');
  style.textContent = 'body{font:14px system-ui,sans-serif;margin:24px;color:#111} h1{font-size:22px} article{border-top:1px solid #bbb;padding:8px 0;break-inside:avoid} p{white-space:pre-wrap;overflow-wrap:anywhere;margin:4px 0} @media print{button{display:none}}';
  doc.head.append(style);
  const heading = doc.createElement('h1'); heading.textContent = report.title;
  doc.body.replaceChildren(heading);
  for (const [index,row] of report.rows.entries()) {
    const entry = doc.createElement('article');
    const number = doc.createElement('h2'); number.textContent = String(index + 1); entry.append(number);
    row.forEach((value,i) => { const field = doc.createElement('p'); const label = doc.createElement('strong'); label.textContent = (report.headers[i] ?? '') + ': '; const text = doc.createElement('bdi'); text.textContent = value; field.append(label,text); entry.append(field); });
    doc.body.append(entry);
  }
  if (!report.rows.length) { const empty = doc.createElement('p'); empty.textContent = t('report_print_empty'); doc.body.append(empty); }
}

export function Reports() {
  const [busy,setBusy] = useState(false);
  const [error,setError] = useState('');
  async function download(kind:string, format:'csv'|'pdf') {
    setBusy(true); setError('');
    try { await downloadReport(kind,format); }
    catch(e) { setError(e instanceof Error ? e.message : t('unable_to_download_report_a9de6dd')); }
    finally { setBusy(false); }
  }
  async function print(kind: string) {
    const popup = window.open('', '_blank');
    if (!popup) { setError(t('report_popup_blocked')); return; }
    popup.opener = null;
    popup.document.body.textContent = t('report_print_loading');
    setBusy(true); setError('');
    try {
      const table = await apiRequest<ReportTable>(`/reports/${encodeURIComponent(kind)}/json`);
      if (popup.closed) return;
      populatePrintDocument(popup.document,table,language());
      const button = popup.document.createElement('button'); button.textContent=t('report_print_button'); button.onclick=()=>popup.print(); popup.document.body.prepend(button);
    } catch(e) { popup.close(); setError(e instanceof Error?e.message:t('unable_to_download_report_a9de6dd')); }
    finally { setBusy(false); }
  }
  return <section className="panel" aria-labelledby="reports-title"><h3 id="reports-title">{t('reports_and_exports_503ab08')}</h3><p>{t('export_your_organisation_s_records_reports_a_10275a6')}</p><p>{t('report_unicode_help')}</p>{error && <p role="alert" className="error">{error}</p>}<ul className="admin-list">{reports.map(report => <li key={report.id}><div><strong>{report.label}</strong><p>{report.detail}</p></div><button disabled={busy} className="secondary" onClick={()=>download(report.id,'csv')}>{t('csv_3281188')}</button><button disabled={busy} className="secondary" onClick={()=>download(report.id,'pdf')}>{t('pdf_d613d88')}</button><button disabled={busy} className="secondary" onClick={()=>void print(report.id)}>{t('report_print_button')}</button></li>)}</ul></section>;
}
