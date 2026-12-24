import React from "react";
import { native, nativeAvailable } from "./api";
import { useTranslation } from "./interface-language.mjs";

// Links to the proxy-chain migration section. Shown when imported nodes still
// carry an unresolved relay hop, so the chain must be rebuilt in Marchwarden.
export function ProxyMigrationGuide({ onError }) {
  const tr = useTranslation();
  async function openGuide(event) {
    if (!nativeAvailable()) return;
    event.preventDefault();
    try { await native("appReference", {kind: "proxy-migration"}); }
    catch (err) { onError(err.message); }
  }
  return <a href="https://github.com/arthurpanhku/MarchWarden/blob/main/docs/guide/network.md#%E6%8A%8A%E5%8E%9F%E5%AE%A2%E6%88%B7%E7%AB%AF%E7%9A%84%E4%BB%A3%E7%90%86%E9%93%BE%E8%BF%81%E5%88%B0-warden" onClick={openGuide} target="_blank" rel="noopener noreferrer">{tr("使用文档")}</a>;
}
