import React, { useState } from "react";
import { ShieldX } from "lucide-react";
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
  return <section className="egress-refusals" aria-label={tr("门禁拒绝记录")}>
    <h4>{tr("门禁拒绝记录")}</h4>
    <p>{tr("环境尝试访问但被拒绝的去向，以及拒绝它的那条规则。重试会被合并计数，不会把其他记录挤掉。")}</p>
    <div className="egress-refusals-actions">
      <button disabled={busy} onClick={load}>{busy ? tr("读取中…") : tr("读取拒绝记录")}</button>
    </div>
    {error && <p role="alert"><SafetyMessage message={error} /></p>}
    {report && <div aria-live="polite">
      {report.destinations.length === 0
        ? <p className="egress-refusals-empty">{tr("记录中没有被拒绝的去向。")}</p>
        : <>
          {/* One sentence, not three fragments: a translation has to be
              free to put the numbers where its own grammar wants them. */}
          <p>{tr("共拒绝 {0} 次，涉及 {1} 个去向。", report.attempts, report.destinations.length)}</p>
          <table className="egress-refusals-table">
            <thead><tr>
              <th scope="col">{tr("去向")}</th>
              <th scope="col">{tr("次数")}</th>
              <th scope="col">{tr("最近一次")}</th>
              <th scope="col">{tr("规则")}</th>
            </tr></thead>
            <tbody>
              {report.destinations.map(row => <tr key={`${row.network} ${row.destination} ${row.rule}`}>
                <td><span className="egress-network">{row.network}</span> {row.destination}</td>
                <td className="egress-attempts">{row.attempts}</td>
                <td>{when(row.last)}</td>
                <td className="egress-rule"><ShieldX size={14} aria-hidden="true" /> {row.rule}</td>
              </tr>)}
            </tbody>
          </table>
        </>}
    </div>}
  </section>;
}
