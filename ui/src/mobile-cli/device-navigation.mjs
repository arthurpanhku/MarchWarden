export function deviceCommand(action, fields = {}) {
  const message = { action, ...fields };
  if (window.webkit?.messageHandlers?.wardenDevices) {
    window.webkit.messageHandlers.wardenDevices.postMessage(message);
    return true;
  } else if (window.WardenDevices?.postMessage) {
    window.WardenDevices.postMessage(JSON.stringify(message));
    return true;
  }
  return false;
}
