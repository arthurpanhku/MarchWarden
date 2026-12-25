import React, { useState } from "react";
import { ShieldCheck, ShieldX } from "lucide-react";
import { api } from "./api";
import { SafetyMessage } from "./safety-message";
import "./egress-refusals.css";
import { useTranslation } from "./interface-language.mjs";

// What the gate turned away. The isolation report says how the environment is
// configured; this says what it actually tried to reach and was refused, so a
// closed gate can be shown rather than only asserted.
export function EgressRefusals() {
  const tr = useTranslation();
  const [report, setReport] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function load() {
    setBusy(true); setError(""); setReport(null);
    try { setReport(await api("/egress/refusals")); }
    catch (error) { setError(error.message); }
    finally { setBusy(false); }
  }

  const when = time => new Date(time).toLocaleString();
  const rows = report?.destinations ?? [];
  const refused = rows.filter(row => !row.allowed);
  const allowed = rows.filter(row => row.allowed);
  const attempts = list => list.reduce((sum, row) => sum + row.attempts, 0);

  // Where the environment went and where it was turned away are different
  // questions. One list would bury a handful of refusals under everything it
  // legitimately reached.
  const table = (title, list) => list.length === 0 ? null : <>
    <h5>{title}</h5>
    <p>{tr("共 {0} 次，涉及 {1} 个去向。", attempts(list), list.length)}</p>
    <table className="egress-refusals-table">
      <thead><tr>
        <th scope="col" className="egress-destination">{tr("去向")}</th>
        <th scope="col" className="egress-attempts">{tr("次数")}</th>
        <th scope="col" className="egress-when">{tr("最近一次")}</th>
        <th scope="col" className="egress-rule">{tr("规则")}</th>
      </tr></thead>
      <tbody>
        {list.map(row => <tr key={`${row.network} ${row.destination} ${row.rule}`}>
          <td className="egress-destination"><span className="egress-network">{row.network}</span> {row.destination}</td>
          <td className="egress-attempts">{row.attempts}</td>
          <td className="egress-when">{when(row.last)}</td>
          <td className="egress-rule">{row.allowed
            ? <ShieldCheck size={14} aria-hidden="true" />
            : <ShieldX size={14} aria-hidden="true" />} {row.rule}</td>
        </tr>)}
      </tbody>
    </table>
  </>;

  // The page header above already names this panel; repeating the name here
  // just pushes the content down and reads as two headings for one thing.
  return <section className="egress-refusals" aria-label={tr("门禁去向记录")}>
    <p>{tr("环境去过哪里、被拦在哪里，以及放行或拒绝它的那条规则。重复的去向会被合并计数，不会把其他记录挤掉。")}</p>
    <div className="egress-refusals-actions">
      <button disabled={busy} onClick={load}>{busy ? tr("读取中…") : tr("读取去向记录")}</button>
    </div>
    {error && <p role="alert"><SafetyMessage message={error} /></p>}
    {report && <div aria-live="polite">
      {rows.length === 0
        ? <p className="egress-refusals-empty">{tr("记录中还没有去向。")}</p>
        : table(tr("已拒绝"), refused)}
      {/* An empty list means the environment reached nothing only when the
          record is being kept. Without this note the two read alike, and
          "nobody was writing it down" would pass for "it went nowhere". */}
      {/* What was recorded is shown whatever the switch says now. Turning
          recording off stops new destinations being kept; it does not unmake
          the ones already written, and hiding them would be the panel saying
          there is no evidence while the evidence sits in the file. The switch
          only explains what happens from here. */}
      {allowed.length > 0 ? table(tr("已放行"), allowed) : <h5>{tr("已放行")}</h5>}
      {!report.recordingAllowed && <p className="egress-refusals-empty">
        {allowed.length > 0
          ? tr("放行的去向当前未在记录，下面是开启期间留下的。在 network 策略文件中加入 record destinations 可继续记录。")
          : tr("放行的去向未记录。在 network 策略文件中加入 record destinations 即可开始记录。")}
      </p>}
    </div>}
  </section>;
}
