import React, { useState } from "react";
import { ShieldCheck, ShieldX } from "lucide-react";
import { api } from "./api";
import { SafetyMessage } from "./safety-message";
import "./egress-refusals.css";
import { egressGroups, groupEgressRecords, egressOutcomeLabel } from "./egress-record.mjs";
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
  const groups = groupEgressRecords(rows);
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
        <th scope="col">{tr("结果")}</th>
        <th scope="col" className="egress-rule">{tr("规则")}</th>
      </tr></thead>
      <tbody>
        {list.map(row => <tr key={`${row.network} ${row.destination} ${row.rule} ${row.stage} ${row.outcome} ${row.mode}`}>
          <td className="egress-destination"><span className="egress-network">{row.network}</span> {row.destination}</td>
          <td className="egress-attempts">{row.attempts}</td>
          <td className="egress-when">{when(row.last)}</td>
          <td>{tr(egressOutcomeLabel(row))}{row.policy_violation && row.outcome !== "would_block" && <> · {tr("监控发现：本应阻断")}</>}</td>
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
    <p>{tr("准入判定、监控偏差和传输结果分开记录。准入允许不代表连接成功；连接建立不代表发送了业务数据。重复记录会合并计数。")}</p>
    <div className="egress-refusals-actions">
      <button disabled={busy} onClick={load}>{busy ? tr("读取中…") : tr("读取去向记录")}</button>
    </div>
    {error && <p role="alert"><SafetyMessage message={error} /></p>}
    {report && <div aria-live="polite">
      {rows.length === 0 && <p className="egress-refusals-empty">{tr("记录中还没有去向。")}</p>}
      {egressGroups.map(([key, title]) => groups[key].length > 0 &&
        <React.Fragment key={key}>{table(tr(title), groups[key])}</React.Fragment>)}
      {!report.recordingAllowed && <p className="egress-refusals-empty">
        {tr("成功准入和传输结果当前未完整记录。在 network 策略文件中加入 record destinations 可开启记录；拒绝、失败和监控偏差仍会记录。")}
      </p>}
    </div>}
  </section>;
}
