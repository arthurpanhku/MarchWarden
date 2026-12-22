import { useSyncExternalStore } from "react";

export const isWindowVisible = () =>
  document.visibilityState !== "hidden" && window.wardenWindowVisible !== false;

export const isWindowFocused = () => {
  if (!isWindowVisible()) return false;
  if (typeof window.wardenWindowFocused === "boolean") return window.wardenWindowFocused;
  return document.hasFocus();
};

export function subscribeWindowVisibility(notify) {
  document.addEventListener("visibilitychange", notify);
  window.addEventListener("warden-window-visibility", notify);
  return () => {
    document.removeEventListener("visibilitychange", notify);
    window.removeEventListener("warden-window-visibility", notify);
  };
}

function subscribeFocus(notify) {
  const unsubscribe = subscribeWindowVisibility(notify);
  window.addEventListener("warden-window-focus", notify);
  window.addEventListener("focus", notify);
  window.addEventListener("blur", notify);
  return () => {
    unsubscribe();
    window.removeEventListener("warden-window-focus", notify);
    window.removeEventListener("focus", notify);
    window.removeEventListener("blur", notify);
  };
}

export function useWindowVisibility() {
  return useSyncExternalStore(subscribeWindowVisibility, isWindowVisible);
}

export function useWindowFocus() {
  return useSyncExternalStore(subscribeFocus, isWindowFocused);
}
