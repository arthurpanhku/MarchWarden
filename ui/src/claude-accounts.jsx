import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { Check, Globe2, Monitor, GripVertical, Layers, Pencil, Plus, RefreshCw, SlidersHorizontal, TerminalSquare, Timer, Trash2 } from "lucide-react";
import { Modal, TerminalView } from "./views";
import { api } from "./api";
import { InlineSelect } from "./inline-select";
import crabIcon from "./claude-account-crab.svg";
import "./claude-accounts.css";
import { activeInterfaceLanguage, translate, useTranslation } from "./interface-language.mjs";
import { localizeBackendMessage } from "./backend-message.mjs";
import { AccountPrivacyToggle, accountCaption, useAccountPrivacy } from "./account-privacy";
import { AgentAccounts } from "./agent-accounts";
import { accountRedactor, showText } from "./account-privacy-state.mjs";
import { isWindowVisible, subscribeWindowVisibility, useWindowVisibility } from "./window-visibility";

// Ordinary reads never start an upstream usage query.
export function useClaudeAccounts() {
  const hideNames = useAccountPrivacy();
  const [registry, setRegistry] = useState(null);
  const [error, setError] = useState("");
  const generation = useRef(0);
  const pendingMutation = useRef(0);
  const polling = useRef(false);
  const promptedReplacement = useRef("");
  const load = useCallback(async (change, visiblePanel = false) => {
    if (!change && (pendingMutation.current || (visiblePanel && polling.current))) return;
    const request = ++generation.current;
    if (change) pendingMutation.current++;
    else if (visiblePanel) polling.current = true;
    try {
      const value = await api(visiblePanel ? "/claude-accounts?panel=visible" : "/claude-accounts", change);
      if (!Array.isArray(value?.accounts)) throw new Error("无法读取 Claude 账号列表");
      if (generation.current === request) {
        if (!value.replacement) promptedReplacement.current = "";
        setRegistry(value);
        setError("");
      }
      return value.accounts;
    } catch (e) {
      if (generation.current === request) setError(e.message);
      if (change) throw e;
    } finally {
      if (change) pendingMutation.current--;
      else if (visiblePanel) polling.current = false;
    }
  }, []);
  useEffect(() => { load(); return () => { generation.current++; }; }, [load]);
  return { hideNames, replacement: registry?.replacement, promptedReplacement, accounts: registry?.accounts ?? null, detected: registry?.detected,
    detectionStatus: registry?.detection_status, detectionError: registry?.detection_error,
    defaultAccount: registry?.default_account,
    loginNotice: registry?.login_notice, error, load };
}

const statusLabels = {
  pending: "等待登录", ready: "已登录", signed_out: "需要登录",
  duplicate: "账号已在列表中", changed: "登录身份已改变",
};
const localTimestampCache = new Map();
const timeLabel = (seconds) => {
  const lang = activeInterfaceLanguage();
  let formatter = localTimestampCache.get(lang);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(lang, {
      month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit",
    });
    localTimestampCache.set(lang, formatter);
  }
  return formatter.format(seconds * 1000);
};

const ageUnit = (elapsed) => elapsed < 3600 ? 60 : elapsed < 86400 ? 3600 : 86400;
function relativeTimeLabel(seconds, now) {
  const elapsed = Math.max(0, now - seconds);
  if (elapsed < 60) return translate("刚刚");
  if (elapsed < 3600) return translate("{0} 分钟前", Math.floor(elapsed / 60));
  if (elapsed < 86400) return translate("{0} 小时前", Math.floor(elapsed / 3600));
  return translate("{0} 天前", Math.floor(elapsed / 86400));
}

function DetectedProfile({ profile, usageEnvironment, busy, join, perform, change }) {
  const tr = useTranslation();
  const hideNames = useAccountPrivacy();
  const caption = hideNames ? tr("普通终端账号") : profile.email;
  return <article className="claude-profile claude-detected" aria-label={caption}>
    <div className="claude-profile-heading">
      <span className="claude-profile-avatar" aria-hidden="true"><img src={crabIcon} alt="" /></span>
      <div className="claude-profile-identity">
        <div className="claude-profile-name">
          <h4 title={caption}>{caption}</h4>
          {profile.plan && <span className="claude-profile-plan">{profile.plan}</span>}
        </div>
        <div className="claude-profile-meta">
          <span className="claude-profile-status">{tr("普通终端 · 已发现，未加入")}</span>
          {!hideNames && profile.organization && <span className="claude-profile-email" title={profile.organization}>{profile.organization}</span>}
        </div>
      </div>
    </div>
    <div className="claude-profile-actions">
      <button className="quiet-button" disabled={busy} onClick={join}><Plus size={14} />{tr("加入账号列表")}</button>
    </div>
  </article>;
}

// The guest account helper reports configuration conflicts it met while
// preparing this account. Each notice disappears once it is resolved.
const noticeTexts = (tr) => ({
  resource_conflict: [tr("同名配置冲突"), tr("此账号和共享位置各有一份同名内容，两份都已保留。请把此账号中的内容合并到共享文件，再删除此账号中的这一份。")],
  link_conflict: [tr("链接指向共享位置之外"), tr("此账号中的这一项链接到共享位置之外，未作改动。确认不再需要后，删除该链接即可改用共享内容。")],
  memory_conflict: [tr("项目记忆冲突"), tr("项目记忆不一致且无法自动合并，此账号本次使用自己的项目记忆。请手动合并两份内容。")],
  memory_merged: [tr("项目记忆已自动合并"), tr("项目记忆已自动合并。此账号原来的内容已另存为带后缀的文件，备份也已保留。")],
  plugins_separate: [tr("插件单独保留"), tr("插件市场来源不同，此账号的插件单独保留。来源一致后会恢复共享。")],
  removal_blocked: [tr("已恢复未确认的删除"), tr("这些条目消失时没有卸载记录，已恢复。如确需删除，请再执行一次删除。")],
  registry_corrupt: [tr("插件登记已重建"), tr("无法读取的插件登记已移到一旁并重新建立。如有插件缺失，请重新安装。")],
  mcp_kept: [tr("已保留此账号的 MCP 服务器"), tr("共享的 MCP 服务器在没有删除记录的情况下消失，已保留此账号中的副本。")],
});

// Item, paths and unrecognized messages come from the guest; `redact` masks
// account names in them while names are hidden.
function ProfileNotices({ notices, redact = showText }) {
  const tr = useTranslation();
  if (!notices?.length) return null;
  const texts = noticeTexts(tr);
  return notices.map((notice) => {
    const [title, advice] = texts[notice.kind] || [tr("账号配置提示"), redact(notice.message)];
    return <p className="field-help claude-profile-notice" role="status" key={notice.id}
      title={notice.since ? timeLabel(notice.since) : undefined}>
      <strong>{title}</strong>{notice.item && <>{" · "}<code>{redact(notice.item)}</code></>}
      {notice.local && <><br />{tr("此账号：")}<code>{redact(notice.local)}</code></>}
      {notice.shared && <><br />{tr("共享位置：")}<code>{redact(notice.shared)}</code></>}
      {(advice || notice.message) && <><br />{advice || redact(notice.message)}</>}
    </p>;
  });
}

const accountNumber = number => "#" + String(number).padStart(2, "0");

function AccountNameForm({ profile, busy, perform, change }) {
  const tr = useTranslation();
  const [draft, setDraft] = useState(null);
  const saved = profile.name || "";
  const value = draft ?? saved;
  return <form className="claude-account-setting-form" onSubmit={event => {
    event.preventDefault();
    if (!busy && value.trim() && value !== saved) perform(async () => {
      const accounts = await change({ action: "update", id: profile.id, name: value });
      if (!accounts?.some(account => account.id === profile.id && account.name === value)) {
        throw new Error(tr("当前后台没有提供所需功能。请确认应用与后台已完成更新。"));
      }
      setDraft(null);
    });
  }}>
    <label><span>{tr("账号命令名")}</span>
      <input dir="auto" autoCapitalize="none" autoComplete="off" spellCheck={false} required
        placeholder="sarah" value={value} readOnly={busy} onChange={event => setDraft(event.target.value)}
        onKeyDown={event => { if (event.key === "Escape" && !busy && !event.nativeEvent.isComposing) { event.preventDefault(); setDraft(null); } }} />
    </label>
    <button type="submit" aria-label={tr("保存名称")} disabled={busy || !value.trim() || value === saved}>{tr("保存")}</button>
  </form>;
}

function ProfileCard({ accountBrowsers, isDefault, profile, index, total, reorderable, dragState, onDragStart, onDragOver, onDrop, onDragEnd, onMove, environment, usageEnvironment, busy, active, defaultActive, perform, change, login, previewReplacement, cancelDraft, removeAccount, openAccountBrowser, openAccountDesktop, redact }) {
  const tr = useTranslation();
  const [renaming, setRenaming] = useState(false);
  const [configOpen, setConfigOpen] = useState(false);
  const [label, setLabel] = useState("");
  const hideNames = useAccountPrivacy();
  // An open note editor holds the stored note; hiding names discards it so the
  // editor does not reappear with that text when names are shown again.
  useEffect(() => { if (hideNames) { setRenaming(false); setLabel(""); } }, [hideNames]);
  const caption = accountCaption(profile, hideNames, tr);
  const displayName = hideNames ? caption : profile.label || profile.email;
  const fromTerminal = profile.source === "default";
  const isDraft = !fromTerminal && !profile.email && ["pending", "signed_out", "duplicate"].includes(profile.status);
  const savedLabel = label.trim() || profile.email;

  const codeStatusTitle = profile.code_unlinked ? tr("Code 待授权") : "Code · " + (statusLabels[profile.status] ? tr(statusLabels[profile.status]) : tr("状态未知"));
  const desktopStatusTitle = profile.desktop_status === "ready" ? tr("Desktop 已授权")
    : profile.desktop_status === "identity_conflict" ? tr("Desktop 登录身份不匹配")
    : profile.desktop_instance_id ? tr("Desktop 待登录") : tr("Desktop 首次使用时授权");
  const canDrag = reorderable && !busy && !renaming;
  const isDragging = dragState?.fromId === profile.id;
  const dropPos = dragState?.overId === profile.id && dragState.fromId !== profile.id ? dragState.position : undefined;
  return <article
    className={`claude-profile${canDrag ? " is-reorderable" : ""}${isDragging ? " is-dragging" : ""}`}
    aria-label={caption}
    data-enabled={profile.enabled}
    data-drop-position={dropPos}
    draggable={canDrag}
    onDragStart={(e) => { if (canDrag) onDragStart?.(e, profile.id); }}
    onDragOver={(e) => { if (canDrag) onDragOver?.(e, profile.id); }}
    onDrop={(e) => { if (canDrag) onDrop?.(e, profile.id); }}
    onDragEnd={() => onDragEnd?.()}
  >
    <div className={`claude-profile-heading${reorderable ? " has-reorder" : ""}`}>
      {reorderable && (
        <button
          type="button"
          className="icon-button claude-drag-handle"
          disabled={busy}
          aria-label={`${tr("账号优先顺序")} · ${displayName}`}
          title={tr("拖动调整优先顺序（支持上下方向键）")}
          onKeyDown={(e) => {
            if (e.key === "ArrowUp" && index > 0) {
              e.preventDefault();
              onMove?.(index, index - 1);
            } else if (e.key === "ArrowDown" && index < total - 1) {
              e.preventDefault();
              onMove?.(index, index + 1);
            }
          }}
        >
          <GripVertical size={14} />
          <span className="claude-rank-badge">{index + 1}</span>
        </button>
      )}
      <span className="claude-profile-avatar" aria-hidden="true"><img src={crabIcon} alt="" /></span>
      <div className="claude-profile-identity">
        {renaming && !hideNames ? <form className="claude-profile-rename" onSubmit={(e) => {
          e.preventDefault();
          perform(async () => { await change({ action: "update", id: profile.id, label: savedLabel }); setRenaming(false); });
        }}>
          <input autoFocus aria-label={tr("账号备注")} maxLength={64} placeholder={profile.email || tr("账号名称")} value={label} onChange={(e) => setLabel(e.target.value)} />
          <button disabled={busy || !savedLabel} aria-label={tr("保存备注")}><Check size={15} /></button>
          <button type="button" disabled={busy} onClick={() => setRenaming(false)}>{tr("取消")}</button>
        </form> : <div className="claude-profile-name">
          <h4 title={caption}>{caption}</h4>
          {isDefault && <span className="claude-profile-plan">{tr("默认账号")}</span>}
          {profile.plan && <span className="claude-profile-plan">{profile.plan}</span>}
          {active > 0 && <span className="claude-profile-active-chip" title={active + " " + tr("个终端仍在运行")}>{active} {tr("运行中")}</span>}
          {!hideNames && <button type="button" className="icon-button claude-profile-edit" disabled={busy} aria-label={tr("修改 {0} 的备注", (displayName))}
            title={tr("账号备注")}
            onClick={() => { setLabel(profile.label === profile.email ? "" : profile.label || ""); setRenaming(true); }}><Pencil size={13} /></button>}
        </div>}
        <div className="claude-profile-meta">
          <span className="claude-status-pill" data-ready={!profile.code_unlinked && profile.status === "ready"} title={codeStatusTitle}>{profile.code_unlinked ? codeStatusTitle : "Code"}</span>
          <span className="claude-status-pill" data-ready={profile.desktop_status === "ready"} title={desktopStatusTitle}>Desktop</span>
          {!hideNames && profile.email && (profile.email !== displayName || profile.organization) && <span className="claude-profile-email" title={[profile.email, profile.organization].filter(Boolean).join(" · ")}>
            {[profile.email !== displayName && profile.email, profile.organization].filter(Boolean).join(" · ")}
          </span>}
        </div>
      </div>
      <label className="check-line claude-participation" title={profile.enabled ? tr("已启用") : tr("已停用")}>
        <input type="checkbox" aria-label={tr("启用此账号")} checked={profile.enabled} disabled={busy}
          onChange={(e) => { const enabled = e.target.checked; perform(() => change({ action: "update", id: profile.id, enabled })); }} />
        <span className="claude-switch-track" aria-hidden="true" />
      </label>
    </div>
    {!hideNames && <p className="claude-profile-command">
      <span>{tr(profile.name ? "终端" : "账号命令名")}</span>
      {profile.name ? <code dir="ltr">warden {profile.name}</code> : <span>{tr("未设置")}</span>}
    </p>}
    {configOpen && (
      <div className="claude-profile-config">
        <dl className="claude-account-details">
          {!!profile.number && <div><dt>{tr("MarchWarden 编号")}</dt><dd><bdi>{accountNumber(profile.number)}</bdi></dd></div>}
          {!hideNames && <div><dt>{tr("MarchWarden ID")}</dt><dd><code dir="ltr">{profile.id}</code></dd></div>}
          {!hideNames && <div><dt>{tr("Claude 邮箱")}</dt><dd>{profile.email ? <bdi>{profile.email}</bdi> : "—"}</dd></div>}
        </dl>
        {!hideNames && <AccountNameForm profile={profile} busy={busy} perform={perform} change={change} />}
      </div>
    )}
    {!fromTerminal && defaultActive > 0 && <p className="field-help">
      {tr("其中") + " "}{defaultActive}{" " + tr("个工作终端仍使用普通终端的登录。若普通终端已换号，请重新打开这些会话确认身份。")}
    </p>}
    {fromTerminal && ["changed", "signed_out"].includes(profile.status) && <p className="field-help">
      {profile.status === "changed" ? tr("普通终端已换号，此账号暂不可用。新身份将单独归档。") : tr("普通终端已退出。要继续使用此账号，请先重新登录原身份。")}
      {active > 0 && " " + tr("原工作终端仍保留首次绑定的标签。请重新打开工作会话确认身份。")}
    </p>}
    {!fromTerminal && profile.status === "changed" && <div className="claude-rebind-action">
      <span>{tr("登录身份已改变")}</span>
      {hideNames ? <span>{tr("请先显示账号名以确认要绑定的账号。")}</span> :
        <button className="text-button" disabled={busy || !!environment || active > 0}
          onClick={() => perform(() => previewReplacement(profile))}>{tr("更换绑定账号")}</button>}
    </div>}
    {profile.status === "duplicate" && <p className="field-help">{tr("同一订阅只登记一次。请在此位置登录另一个账号。")}</p>}
    {profile.desktop_status === "identity_conflict" && <p className="field-help">{desktopStatusTitle}。{tr("请在 Desktop 中登录当前绑定的账号。")}</p>}
    {profile.desktop_import_failed && <p className="field-help">{tr("未能导入 Desktop 会话。原会话已保留。")}</p>}
    <ProfileNotices notices={profile.notices} redact={redact} />
    <div className="claude-profile-actions">
      {accountBrowsers && <button className="quiet-button" disabled={busy || !!environment}
        onClick={() => perform(() => openAccountBrowser(profile))}>
        <Globe2 size={14} />{tr("打开浏览器")}
      </button>}
      {accountBrowsers && <button className="quiet-button" disabled={busy || !!environment}
        onClick={() => perform(() => openAccountDesktop(profile))}>
        <Monitor size={14} />{tr("打开 Desktop")}
      </button>}
      {fromTerminal ? <span className="claude-profile-source">{tr("普通终端账号")}</span> :
        <button className="quiet-button" disabled={busy || !!environment || active > 0} onClick={() => perform(() => login(profile.id))}>
          <TerminalSquare size={14} />{profile.status === "ready" || profile.status === "changed" ? tr("重新授权 Code") : tr("授权 Code")}</button>}
      <button type="button" className={`quiet-button claude-config-toggle ${configOpen ? "open" : ""}`} aria-expanded={configOpen} onClick={() => setConfigOpen(!configOpen)}>
        <SlidersHorizontal size={13} />{tr("设置")}
      </button>
      {isDraft ? (
        !active && <button className="text-button" disabled={busy} onClick={() => perform(() => cancelDraft(profile))}>{tr("撤销添加")}</button>
      ) : (
        <button
          type="button"
          className="icon-button claude-profile-delete"
          disabled={busy || active > 0}
          aria-label={tr("删除账号")}
          title={active > 0 ? tr("请先关闭该账号的终端，再删除账号") : tr("删除账号")}
          onClick={(event) => perform(() => removeAccount(profile, event.currentTarget))}
        >
          <Trash2 size={14} />
        </button>
      )}
    </div>
  </article>;
}

export function ClaudeAccountsPanel({ loginInBrowser, openDefaultDesktop, restoreDefaultDesktop, accountBrowsers, store, running, environmentBusy, tabs, login, enrollmentID, returnToLogin, cancelLogin, openAccountBrowser, openAccountDesktop, onConfirm, onLoginTab, onStatus, terminalVisible }) {
  const tr = useTranslation();
  const { accounts, detected, detectionStatus, detectionError, loginNotice, load, error } = store;
  const [busy, setBusy] = useState(false);
  const [adding, setAdding] = useState(false);
  const [replacement, setReplacement] = useState(null);
  const [desktopGuide, setDesktopGuide] = useState(null);
  const [openLoginTerminal, setOpenLoginTerminal] = useState("");
  const [schedulingOpen, setSchedulingOpen] = useState(false);
  const [accountLabel, setAccountLabel] = useState("");
  const namedLogin = accountBrowsers && (!store.hideNames || !!accountLabel);
  const nameHidden = namedLogin && store.hideNames;
  const [requestingUsage, setRequestingUsage] = useState(false);
  const windowVisible = useWindowVisibility();
  const [actionError, setActionError] = useState("");
  const [dragState, setDragState] = useState(null);
  const redact = useMemo(() => store.hideNames ? accountRedactor({ accounts, detected,
    values: [[accountLabel, tr("Claude 账号")]] }, tr) : showText, [store.hideNames, accounts, detected, accountLabel, tr]);
  const reorderable = (accounts?.length || 0) > 1;
  const codeAccounts = accounts?.filter(a => a.email) || [];
  const selectedDefault = store.defaultAccount === "auto" || codeAccounts.some(a => a.id === store.defaultAccount)
    ? store.defaultAccount : "";
  const applyOrder = (order) => {
    perform(() => load({ action: "order", order }));
  };
  const moveAccount = (fromIndex, toIndex) => {
    if (!accounts || fromIndex === toIndex || toIndex < 0 || toIndex >= accounts.length) return;
    const order = accounts.map((a) => a.id);
    const [moved] = order.splice(fromIndex, 1);
    order.splice(toIndex, 0, moved);
    applyOrder(order);
  };
  const onDragStart = (event, id) => {
    event.dataTransfer.effectAllowed = "move";
    try { event.dataTransfer.setData("text/plain", id); } catch {}
    setDragState({ fromId: id, overId: id, position: "before" });
  };
  const onDragOver = (event, id) => {
    if (!dragState || dragState.fromId === id) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    const rect = event.currentTarget.getBoundingClientRect();
    const position = event.clientY > rect.top + rect.height / 2 ? "after" : "before";
    if (dragState.overId !== id || dragState.position !== position) {
      setDragState({ ...dragState, overId: id, position });
    }
  };
  const onDrop = (event, targetId) => {
    event.preventDefault();
    if (!dragState || !accounts) { setDragState(null); return; }
    const { fromId, position } = dragState;
    setDragState(null);
    if (fromId === targetId) return;
    const order = accounts.map((a) => a.id);
    const fromIdx = order.indexOf(fromId);
    if (fromIdx < 0) return;
    order.splice(fromIdx, 1);
    let toIdx = order.indexOf(targetId);
    if (toIdx < 0) return;
    if (position === "after") toIdx += 1;
    order.splice(toIdx, 0, fromId);
    applyOrder(order);
  };
  const onDragEnd = () => setDragState(null);
  const visibleProfiles = useMemo(() => detected ? [detected, ...(accounts || [])] : accounts, [accounts, detected]);
  const environment = !running || detectionStatus === "offline" ? "offline" :
    detectionStatus === "update_required" ? "update_required" : "";
  const usageEnvironment = environment;
  const activeCounts = useMemo(() => {
    const counts = new Map();
    for (const tab of tabs) {
      if (!tab.claude_account_id || tab.closed) continue;
      const count = counts.get(tab.claude_account_id) || { all: 0, fromDefault: 0 };
      count.all++;
      if (tab.claude_account_source === "default") count.fromDefault++;
      counts.set(tab.claude_account_id, count);
    }
    return counts;
  }, [tabs]);
  useEffect(() => {
    let requested = false, mounted = true;
    const openPanel = () => {
      if (requested || !isWindowVisible()) return;
      requested = true;
      load();
    };
    openPanel();
    const unsubscribe = subscribeWindowVisibility(openPanel);
    return () => { mounted = false; unsubscribe(); };
  }, [load, running]);
  useEffect(() => {
    if (!windowVisible) return;
    const timer = setInterval(() => load(undefined, true), 12000);
    return () => clearInterval(timer);
  }, [load, windowVisible]);
  const perform = async (operation) => {
    if (busy) return;
    setBusy(true);
    setActionError("");
    try { await operation(); }
    catch (e) { setActionError(e.message); }
    finally { setBusy(false); }
  };
  const addDisabled = busy || !!environment || environmentBusy || !!enrollmentID || nameHidden;
  const addAccount = (authorizeCode) => perform(async () => {
    if (addDisabled) return;
    const label = accountLabel.trim();
    if (!namedLogin || !label) {
      if (authorizeCode) {
        await login();
        setAdding(false);
      }
      return;
    }
    const entry = await api("/claude-account-browsers", { label });
    // Registration is durable even if opening the window fails. Retry from the same card.
    setAccountLabel("");
    setAdding(false);
    await load();
    if (authorizeCode) await login(entry.account_id, true);
    else await loginInBrowser(entry);
  });
  const cancelDraft = async (profile) => {
    const last = accounts.length === 1;
    const privateTitle = translate("撤销添加「{0}」？", accountCaption(profile, true, tr));
    if (await onConfirm({ title: store.hideNames ? privateTitle : translate("撤销添加「{0}」？", profile.label), privateTitle,
      body: last
        ? "这是列表中的最后一个账号。撤销后，新建 Claude 终端会沿用环境原有的登录。虚拟机中的资料会保留。"
        : "此账号会从列表中移除，虚拟机中的资料会保留。",
      confirm: "撤销添加" })) {
      await load({ action: "cancel", id: profile.id });
    }
  };
  const removeAccount = async (profile, anchor) => {
    const last = accounts.length === 1;
    const displayName = store.hideNames ? accountCaption(profile, true, tr) : profile.label || profile.email;
    const hasIsolatedDesktop = Boolean(profile.desktop_instance_id && profile.desktop_instance_id !== "default");
    await onConfirm({
      title: translate("删除账号「{0}」？", displayName),
      privateTitle: translate("删除账号「{0}」？", accountCaption(profile, true, tr)),
      body: last
        ? translate("这是列表中的最后一个账号。删除后会从账号管理中移除，新建 Claude 终端将沿用环境原有的登录。虚拟机内的会话历史和资料会保留。")
        : hasIsolatedDesktop
          ? translate("删除后会从账号管理和 Desktop 列表中移除此账号。请先关闭该账号的终端与 Desktop；虚拟机内的会话历史和资料会保留。")
          : translate("删除后会从账号管理中移除此账号。虚拟机内的会话历史和资料会保留。"),
      confirm: translate("删除账号"),
      pendingLabel: translate("正在删除…"),
      danger: true,
      anchor,
      submit: async () => {
        await load({ action: "delete", id: profile.id });
      },
    });
  };
  const previewReplacement = async (profile) => {
    const next = await api("/claude-accounts", { action: "preview_rebind", id: profile.id });
    setReplacement(next);
  };
  const previous = accounts?.find(a => a.id === replacement?.id && a.status === "changed");
  const guideDesktop = accountBrowsers && previous?.desktop_instance_id;
  const importSessions = Boolean(guideDesktop && previous.organization && replacement.importSessions !== false);
  const destination = desktopGuide && accounts?.find(a => a.id === desktopGuide.id &&
    a.desktop_instance_id === desktopGuide.desktop_instance_id && a.email === desktopGuide.email &&
    a.organization === desktopGuide.organization && a.desktop_status !== "ready");
  useEffect(() => {
    const next = store.replacement;
    if (store.hideNames) {
      setReplacement(null);
      setDesktopGuide(null);
    } else if (next && !environment && !enrollmentID && !busy && !replacement && next.identity !== store.promptedReplacement.current) {
      store.promptedReplacement.current = next.identity;
      setActionError("");
      setReplacement(next);
    }
  }, [store.hideNames, store.replacement, store.promptedReplacement, environment, enrollmentID, busy, replacement]);
  const closeReplacement = () => {
    setReplacement(null);
    setActionError("");
  };
  const confirmReplacement = async () => {
    const { id, identity } = replacement;
    try {
      const updated = await load({ action: "rebind", id, identity, import_desktop_history: importSessions });
      const target = updated.find(a => a.id === id);
      if (guideDesktop && target?.desktop_instance_id === guideDesktop && target.desktop_status !== "ready") {
        setDesktopGuide(target);
      }
    } catch (e) {
      closeReplacement();
      await load();
      throw e;
    }
    closeReplacement();
  };
  const joinDetected = async () => {
    try { await load({ action: "join", identity: detected.identity }); }
    catch (e) {
      await load(); // The identity shown when the user clicked may no longer be signed in.
      throw e;
    }
  };
  return <section className="claude-profiles" aria-label={tr("账号管理")}>
    {destination && !store.hideNames && <Modal title={tr("登录原 Desktop")} onClose={() => setDesktopGuide(null)}
      footer={<>
        <button onClick={() => setDesktopGuide(null)}>{tr("稍后")}</button>
        <button className="primary" disabled={busy || !!environment || environmentBusy}
          onClick={() => perform(async () => {
            setDesktopGuide(null);
            await openAccountDesktop(destination, true);
          })}>{tr("打开 Desktop")}</button>
      </>}>
      <div className="modal-body claude-rebind">
        <strong>{accountCaption(destination, false, tr)}</strong>
        <p>{tr("Code 已换号。若 Desktop 仍登录着原账号，请先退出，再登录以下账号。")}</p>
        <bdi>{destination.email}</bdi>
        <small>{destination.organization}</small>
      </div>
    </Modal>}
    {previous && !store.hideNames && <Modal title={tr("更换绑定账号")} onClose={busy ? undefined : closeReplacement}
      footer={<>
        <button disabled={busy} onClick={closeReplacement}>{tr("取消")}</button>
        <button className="primary" disabled={busy || !!environment || !!enrollmentID || environmentBusy}
          onClick={() => perform(confirmReplacement)}>{busy ? tr("正在保存…") : tr("确认更换")}</button>
      </>}>
      <div className="modal-body claude-rebind">
        <strong>{accountCaption(previous, false, tr)}</strong>
        <dl>
          <dt>{tr("原账号：")}</dt>
          <dd><bdi>{previous.email}</bdi>{previous.organization && <small>{previous.organization}</small>}</dd>
          <dt>{tr("新账号")}</dt>
          <dd><bdi>{replacement.email}</bdi>{replacement.plan && <span className="claude-profile-plan">{replacement.plan}</span>}
            {replacement.organization && <small>{replacement.organization}</small>}</dd>
        </dl>
        <p>{tr("保留实例、终端命令和设置。继续旧会话时，对话历史会发送给新账号。Desktop 需单独登录。")}</p>
        {guideDesktop && previous.organization && <label className="check-line">
          <input type="checkbox" checked={importSessions} disabled={busy}
            onChange={event => setReplacement({ ...replacement, importSessions: event.target.checked })} />
          {tr("带入原 Desktop 的本地 Code 会话")}
        </label>}
      </div>
    </Modal>}
    <div className="claude-toolbar">
      <div className="claude-toolbar-title">
        <h4>{tr("Claude 账号列表")}<span>{visibleProfiles?.length ?? "—"}</span></h4>
      </div>
      <div className="claude-toolbar-actions">
        <AccountPrivacyToggle />
        <button type="button" className={`claude-scheduling-trigger ${schedulingOpen ? "open" : ""}`} disabled={accounts === null} aria-expanded={schedulingOpen} onClick={() => setSchedulingOpen(!schedulingOpen)}>
          <SlidersHorizontal size={14} />
          <span>{tr("账号设置")}</span>
        </button>
        <button className="primary" disabled={busy || !!enrollmentID || environmentBusy || !!environment}
          aria-expanded={adding} onClick={() => { setAdding(!adding); setAccountLabel(""); }}><Plus size={15} />{tr("添加账号")}</button>
      </div>
    </div>
    {schedulingOpen && (
      <div className="claude-scheduling-card">
        <div className="claude-scheduling-grid">
          {codeAccounts.length > 0 && <label>{tr("默认账号")}<InlineSelect aria-label={tr("默认账号")}
            value={selectedDefault} aria-disabled={busy}
            onValueChange={id => perform(() => load({ action: "default", id }))}>
            {!selectedDefault && <option value="" disabled>{tr("选择账号")}</option>}
            {codeAccounts.map(a => <option key={a.id} value={a.id} disabled={a.status !== "ready" || a.code_unlinked}>
              {accountCaption(a, store.hideNames, tr)}
            </option>)}
          </InlineSelect></label>}
        </div>
        {reorderable && <p className="claude-order-hint">{tr("直接拖动下方账号卡片调整显示顺序。")}</p>}
      </div>
    )}
    {adding && <form className="claude-add-form" onSubmit={event => {
      event.preventDefault();
      addAccount(!namedLogin);
    }}>
      {namedLogin && <label>{tr("账号名称")}
        {nameHidden
          ? <span>{tr("隐藏 Claude 账号名和邮箱")}</span>
          : <input value={accountLabel} maxLength={64} required onChange={event => setAccountLabel(event.target.value)} />}
      </label>}
      <div>
        <button className="primary" disabled={addDisabled || namedLogin && !accountLabel.trim()}>
          {tr(namedLogin ? "登录 Claude" : "开始授权")}
        </button>
        {namedLogin && <button type="button" disabled={addDisabled}
          onClick={() => addAccount(true)}>{tr("授权 Code")}</button>}
        <button type="button" disabled={busy} onClick={() => setAdding(false)}>{tr("取消")}</button>
      </div>
    </form>}
    {enrollmentID && <div className="claude-add-profile"><span role="status">{tr("正在等待 Claude 授权…")}</span>
      {returnToLogin && <button type="button" onClick={returnToLogin}>{tr("返回登录窗口")}</button>}
      <button type="button" onClick={() => setOpenLoginTerminal(enrollmentID)}>{tr("打开授权终端")}</button>
      <button onClick={() => perform(cancelLogin)}>{tr("取消授权")}</button></div>}
    {enrollmentID && openLoginTerminal === enrollmentID && <Modal title="Claude 账号登录" wide onClose={() => setOpenLoginTerminal("")}>
      <div className="claude-login-terminal">
        <TerminalView key={enrollmentID} session={{id: enrollmentID, kind: "claude-login"}}
          visible={terminalVisible} onStatus={onStatus} onLoginTab={onLoginTab} />
      </div>
    </Modal>}
    {(actionError || error) && <p className="account-error" role="alert">{redact(actionError || error)}</p>}
    {!enrollmentID && loginNotice && <p className="claude-profile-note" role="status">{redact(localizeBackendMessage(loginNotice, tr))}</p>}
    {detectionError && <p className="account-error" role="alert">{redact(localizeBackendMessage(detectionError, tr))}</p>}
    {!running ? <p className="claude-profile-note">{tr("启动 MarchWarden 环境后可检测普通终端的登录，也可登录新账号。")}</p> :
      detectionStatus === "offline" ? <p className="claude-profile-note">{tr("工作环境就绪后可检测和登录账号。")}</p> :
      detectionStatus === "signed_out" && !accounts?.length && <p className="claude-profile-note">{tr("普通终端尚未登录 Claude 订阅。可在其中运行") + " "}<code>claude auth login</code>{tr("，登录后会在这里出现。")}</p>}
    <div className="claude-profile-list" role="region" aria-label={tr("Claude 账号列表")} tabIndex={0}>
      {accounts === null && !error && <p role="status">{tr("正在读取账号…")}</p>}
      {accounts?.length === 0 && !detected && <div className="claude-profile-empty">
        <img src={crabIcon} alt="" /><p>{tr("尚未添加账号")}</p><small>{tr("登录成功后，账号会出现在这里。")}</small>
      </div>}
      <>
        {detected && <DetectedProfile key={detected.identity} profile={detected} usageEnvironment={usageEnvironment} busy={busy || environmentBusy || !!environment}
          perform={perform} change={load}
          join={() => perform(joinDetected)} />}
        {accounts?.map((profile, index) => <ProfileCard isDefault={profile.id === store.defaultAccount} accountBrowsers={accountBrowsers} key={profile.id} profile={profile} index={index} total={accounts.length} reorderable={reorderable} dragState={dragState} onDragStart={onDragStart} onDragOver={onDragOver} onDrop={onDrop} onDragEnd={onDragEnd} onMove={moveAccount} environment={environment} usageEnvironment={usageEnvironment}
          busy={busy || environmentBusy || Boolean(enrollmentID)} perform={perform} change={load} login={login} previewReplacement={previewReplacement} cancelDraft={cancelDraft} removeAccount={removeAccount} openAccountBrowser={openAccountBrowser} openAccountDesktop={openAccountDesktop} redact={redact}
          active={activeCounts.get(profile.id)?.all || 0} defaultActive={activeCounts.get(profile.id)?.fromDefault || 0} />)}
      </>
      {accountBrowsers && (openDefaultDesktop || restoreDefaultDesktop) &&
        <div className="claude-profile-actions">
          {openDefaultDesktop && <button className="quiet-button" disabled={busy || environmentBusy || !!environment} onClick={openDefaultDesktop}>
            <Monitor size={14} />{tr("默认 Desktop")}
          </button>}
          {restoreDefaultDesktop && <button className="quiet-button" disabled={busy || environmentBusy || !!environment} onClick={restoreDefaultDesktop}>
            {tr("恢复默认 Desktop")}
          </button>}
        </div>}
    </div>
    <AgentAccounts running={running} />
  </section>;
}
