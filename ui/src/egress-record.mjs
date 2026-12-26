// Categories come from the server's stage/outcome classification. Legacy
// responses have policy decisions only and cannot establish successful access.
export const egressGroups = [
  ["refused", "已拒绝"],
  ["monitored", "监控发现：本应阻断"],
  ["allowed", "准入允许（不代表连接成功）"],
  ["connected", "传输连接已建立（不代表已发送业务数据）"],
  ["connection_failed", "传输连接失败"],
  ["resolved", "DNS 解析成功"],
  ["dns_failed", "DNS 解析失败"],
  ["other", "其他记录"],
];

export function groupEgressRecords(rows) {
  const groups = Object.fromEntries(egressGroups.map(([key]) => [key, []]));
  for (const row of rows) {
    const category = row.category || (row.stage ? "other" : row.allowed ? "allowed" : "refused");
    (groups[category] ?? groups.other).push(row);
  }
  return groups;
}

export function egressOutcomeLabel(row) {
  if (!row.stage) return "旧版策略记录，最终准入未知";
  return ({ allowed: "准入允许", blocked: "已拒绝", would_block: "监控发现：本应阻断",
    connected: "连接已建立", failed: "失败", resolved: "解析成功" })[row.outcome] ?? "未知结果";
}
