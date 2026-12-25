import React, { useCallback, useEffect, useRef, useState } from "react";
import { Check, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";
import { api } from "./api";
import { Modal } from "./views";
import { useTranslation } from "./interface-language.mjs";
import { localizeBackendMessage } from "./backend-message.mjs";

// Sign-ins of the agents that sign in inside their own app or terminal. The
// workbench keeps saved copies of each one's credential files and swaps which
// copy is live; it never reads what is in them.
export function AgentAccounts({ running }) {
  const tr = useTranslation();
  const [providers, setProviders] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState(null);
  const generation = useRef(0);

  const load = useCallback(async () => {
    const request = ++generation.current;
    try {
      const value = await api("/agent-accounts");
      if (generation.current !== request) return;
      setProviders(Array.isArray(value?.providers) ? value.providers : []);
      setError("");
    } catch (failure) {
      if (generation.current !== request) return;
      setProviders([]);
      setError(failure.message);
    }
  }, []);

  useEffect(() => {
    if (!running) {
      setProviders([]);
      setError("");
      return undefined;
    }
    load();
    return () => { generation.current++; };
  }, [load, running]);

  const act = async (body) => {
    setBusy(true);
    try {
      const value = await api("/agent-accounts", body);
      setProviders(Array.isArray(value?.providers) ? value.providers : []);
      setError("");
      setDialog(null);
    } catch (failure) {
      setError(failure.message);
    } finally {
      setBusy(false);
    }
  };

  if (!running) return null;
  return <section className="agent-accounts" aria-label={tr("其他 Agent 的登录")}>
    <div className="claude-toolbar">
      <div className="claude-toolbar-title"><h4>{tr("其他 Agent 的登录")}</h4></div>
      <div className="claude-toolbar-actions">
        <button type="button" className="quiet-button" disabled={busy} onClick={load} aria-label={tr("刷新")} title={tr("刷新")}>
          <RefreshCw size={14} />
        </button>
      </div>
    </div>
    <p className="claude-profile-note">
      {tr("Codex 和 Gemini 在各自的应用或终端里登录。这里保存它们的登录文件，可以存多份并随时切换。")}
    </p>
    {error && <p className="account-error" role="alert">{localizeBackendMessage(error, tr)}</p>}
    {providers === null && !error && <p role="status">{tr("正在读取登录…")}</p>}
    {providers?.map(provider => <AgentProvider key={provider.provider} provider={provider} busy={busy} onDialog={setDialog} />)}
    {dialog && <AgentDialog dialog={dialog} busy={busy} onClose={() => setDialog(null)} onConfirm={act} />}
  </section>;
}

function AgentProvider({ provider, busy, onDialog }) {
  const tr = useTranslation();
  const unsaved = provider.live && !provider.live_saved;
  return <div className="agent-provider">
    <div className="agent-provider-head">
      <strong>{provider.label}</strong>
      <span className="agent-provider-state">
        {provider.live ? (provider.live_saved ? tr("已登录") : tr("已登录，尚未保存")) : tr("未登录")}
      </span>
      <button type="button" className="quiet-button" disabled={busy || !provider.live}
        title={provider.live ? undefined : tr("先在该 Agent 里登录，才能保存。")}
        onClick={() => onDialog({ action: "save", provider: provider.provider, name: "" })}>
        <Plus size={14} />{tr("保存当前登录")}
      </button>
    </div>
    {unsaved && <p className="claude-profile-note">{tr("当前这份登录还没有保存。保存后才能在多个登录之间切换。")}</p>}
    {provider.accounts.length === 0
      ? <p className="claude-profile-note">{tr("尚未保存登录")}</p>
      : <ul className="agent-account-list">
        {provider.accounts.map(account => <li key={account.id} className={account.active ? "active" : ""}>
          <span className="agent-account-name"><bdi>{account.name}</bdi>
            {account.active && <span className="agent-account-current"><Check size={13} />{tr("使用中")}</span>}
          </span>
          <span className="agent-account-actions">
            {!account.active && <button type="button" className="quiet-button" disabled={busy}
              onClick={() => onDialog({ action: "use", provider: provider.provider, id: account.id, name: account.name })}>
              {tr("切换到这个登录")}
            </button>}
            <button type="button" className="icon-button" disabled={busy} aria-label={tr("重命名")} title={tr("重命名")}
              onClick={() => onDialog({ action: "rename", provider: provider.provider, id: account.id, name: account.name })}>
              <Pencil size={14} />
            </button>
            <button type="button" className="icon-button" disabled={busy} aria-label={tr("删除")} title={tr("删除")}
              onClick={() => onDialog({ action: "delete", provider: provider.provider, id: account.id, name: account.name })}>
              <Trash2 size={14} />
            </button>
          </span>
        </li>)}
      </ul>}
  </div>;
}

function AgentDialog({ dialog, busy, onClose, onConfirm }) {
  const tr = useTranslation();
  const [name, setName] = useState(dialog.action === "rename" ? dialog.name : "");
  const naming = dialog.action === "save" || dialog.action === "rename";
  const title = {
    save: tr("保存当前登录"),
    rename: tr("重命名登录"),
    use: tr("切换登录"),
    delete: tr("删除保存的登录"),
  }[dialog.action];
  const confirm = () => onConfirm(naming
    ? { action: dialog.action, provider: dialog.provider, id: dialog.id, name }
    : { action: dialog.action, provider: dialog.provider, id: dialog.id });
  return <Modal title={title} onClose={busy ? undefined : onClose}
    footer={<>
      <button disabled={busy} onClick={onClose}>{tr("取消")}</button>
      <button className="primary" disabled={busy || (naming && !name.trim())} onClick={confirm}>
        {busy ? tr("正在保存…") : tr("确认")}
      </button>
    </>}>
    <div className="modal-body">
      {naming && <label className="field">
        <span>{tr("登录名称")}</span>
        <input autoFocus value={name} maxLength={40} disabled={busy}
          placeholder={tr("例如：工作")} onChange={event => setName(event.target.value)}
          onKeyDown={event => { if (event.key === "Enter" && name.trim() && !busy) confirm(); }} />
      </label>}
      {dialog.action === "save" && <p>{tr("把该 Agent 当前的登录文件复制一份保存下来。原来的登录不受影响。")}</p>}
      {dialog.action === "use" && <p>{tr("用这份保存的登录替换该 Agent 当前的登录文件。请先关闭它正在运行的会话。")}</p>}
      {dialog.action === "delete" && <p>{tr("只删除这份保存的副本。该 Agent 当前的登录不受影响。")}</p>}
      {!naming && <strong><bdi>{dialog.name}</bdi></strong>}
    </div>
  </Modal>;
}
