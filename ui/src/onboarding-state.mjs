// Starting always requires a node applied by the MarchWarden proxy manager.
// A direct environment leaves on this machine's own network, so there is no
// node to import or apply: requiring one is what made a first run impossible
// for anyone who does not already have a proxy.
export function needsProxySetup(settings, _status, proxy) {
  if (settings?.egress_mode === "direct") return false;
  return !(proxy?.active && proxy?.selected);
}

// Whether a node-related hint can explain why installation has not begun.
// On direct egress no node takes part in getting out, so every such hint is
// not merely unhelpful but false: it tells the reader to import a node that
// the same page has just told them is not needed. Seen while the mirrors
// were being measured, where the footer kept asking for a node although the
// install it belonged to was already under way.
export function proxyHintApplies(settings) {
  return settings?.egress_mode !== "direct";
}

// The egress gate reports a changed exit or environment configuration as this
// message rather than a recovery code. Keep the exact message here; a generic
// network failure should still offer a retry rather than a disruptive restart.
const restartMessages = new Set(["出口地址或环境设置变化需要重启环境"]);

export function needsEnvironmentRestart(status) {
  if (!status || status.safety?.gate?.mode === "open") return false;
  return Boolean(
    (status.job?.error && status.job.recovery === "environment-restart") ||
    restartMessages.has(status.safety?.error) || restartMessages.has(status.job?.error),
  );
}
