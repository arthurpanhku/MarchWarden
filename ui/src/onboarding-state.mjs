// Starting always requires a node applied by the Marchwarden proxy manager.
// A direct environment leaves on this machine's own network, so there is no
// node to import or apply: requiring one is what made a first run impossible
// for anyone who does not already have a proxy.
export function needsProxySetup(settings, _status, proxy) {
  if (settings?.egress_mode === "direct") return false;
  return !(proxy?.active && proxy?.selected);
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
