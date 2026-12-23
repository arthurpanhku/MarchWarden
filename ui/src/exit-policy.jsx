import { InlineSelect } from "./inline-select";
import React from "react";
import { Globe2, LoaderCircle } from "lucide-react";
import { canonicalExitPolicy } from "./safety-state.mjs";
import { activeInterfaceLanguage, useTranslation } from "./interface-language.mjs";

// Every ISO 3166-1 alpha-2 code. Which of them an environment may exit
// through is the operator's policy, so the list suggests all of them and
// favours none; the field itself also accepts a typed code.
const countries =
  ("AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW")
    .split(" ");
const regionNamesCache = new Map();
function regionName(code, locale) {
  let formatter = regionNamesCache.get(locale);
  if (!formatter) {
    try {
      formatter = new Intl.DisplayNames([locale], { type: "region" });
    } catch {
      formatter = new Intl.DisplayNames(["zh-CN"], { type: "region" });
    }
    regionNamesCache.set(locale, formatter);
  }
  try {
    return formatter.of(code) || code;
  } catch {
    return code;
  }
}

export function ExitPolicyFields({
  value,
  onChange,
  observation,
  onProbe,
  busy,
  probing,
  showProbe = true,
}) {
  const tr = useTranslation();
  const policy = { ...canonicalExitPolicy(), ...value };
  const update = (key, next) => onChange({ ...policy, [key]: next });
  const bind = () =>
    onChange(
      policy.mode === "static"
        ? { ...policy, ip: observation.ip }
        : {
            ...policy,
            country_code: observation.country_code || "",
            ...(policy.scope === "city" || policy.scope === "region"
              ? {
                  region: observation.region || "",
                  ...(policy.scope === "city" ? { city: observation.city || "" } : {}),
                }
              : {}),
          },
    );
  return (
    <>
      <div className="section-title">
        <h3>{tr("IP 变化规则")}</h3>
        <p>{tr("任何模式都必须能确认出口国家或地区，确认不了就保持外网关闭。")}</p>
      </div>
      <label className="toggle-row">
        <span>
          <strong>{tr("静态 IP")}</strong>
          <small>{tr("绑定当前最终出口节点；同一节点的 IPv4 地址变化时暂停外网。")}</small>
        </span>
        <input
          type="checkbox"
          role="switch"
          checked={policy.mode === "static"}
          onChange={(e) =>
            update("mode", e.target.checked ? "static" : "dynamic")
          }
        />
      </label>
      {policy.mode === "static" ? (
        <label>
          {tr("绑定的 IPv4 地址")}
          <input
            value={policy.ip}
            placeholder={tr("首次使用此节点时自动检测并绑定")}
            spellCheck="false"
            onChange={(e) => update("ip", e.target.value)}
          />
        </label>
      ) : (
        <>
          <label>
            {tr("动态 IP 的允许范围")}
            <InlineSelect
              aria-label={tr("动态 IP 的允许范围")}
              value={policy.scope}
              onValueChange={(next) => update("scope", next)}
            >
              <option value="city">{tr("同一城市")}</option>
              <option value="region">{tr("同一州／省")}</option>
              <option value="country">{tr("同一国家／地区")}</option>
              <option value="any">{tr("不限地区")}</option>
            </InlineSelect>
          </label>
          {policy.scope !== "any" && (
            <>
              <label>
                {tr("允许的国家／地区代码")}
                <InlineSelect editable
                  aria-label={tr("允许的国家／地区代码")}
                  value={policy.country_code}
                  onValueChange={(next) =>
                    update("country_code", next.toUpperCase())
                  }
                  placeholder={tr("例如 US；留空则在首次保存时绑定")}
                  maxLength={2}
                  spellCheck="false"
                >
                  {countries
                    .map((code) => [code, regionName(code, activeInterfaceLanguage())])
                    .sort((a, b) => a[1].localeCompare(b[1], activeInterfaceLanguage()))
                    .map(([code]) => (
                    <option key={code} value={code}>
                      {regionName(code, activeInterfaceLanguage())}
                    </option>
                  ))}
                </InlineSelect>
              </label>
              {(policy.scope === "city" || policy.scope === "region") && (
                <div className="field-row">
                  <label>
                    {tr("所属州／省")}
                    <input
                      value={policy.region}
                      onChange={(e) => update("region", e.target.value)}
                      placeholder={tr("例如 California")}
                    />
                  </label>
                  {policy.scope === "city" && (
                    <label>
                      {tr("允许的城市")}
                      <input
                        value={policy.city}
                        onChange={(e) => update("city", e.target.value)}
                        placeholder={tr("例如 Los Angeles")}
                      />
                    </label>
                  )}
                </div>
              )}
              <p className="field-help">
                {policy.scope === "city"
                  ? tr("城市同时匹配所属国家和州／省。名称以定位结果为准，建议使用检测结果填写。")
                  : policy.scope === "region"
                    ? tr("州／省同时匹配所属国家，包括日本的都道府县。名称以检测结果为准。")
                    : tr("建议先检测出口，再使用检测到的国家／地区填写。")}
              </p>
            </>
          )}
        </>
      )}
      {(showProbe || (observation && (policy.mode === "static" || policy.scope !== "any"))) && (
        <div className="probe-line">
          {showProbe && (
            <button disabled={busy} onClick={onProbe}>
              {probing ? (
                <LoaderCircle size={15} className="spin" />
              ) : (
                <Globe2 size={15} />
              )}
              {tr("检测当前出口")}
            </button>
          )}
          {observation && (policy.mode === "static" || policy.scope !== "any") && (
            <button
              type="button"
              disabled={busy}
              onClick={bind}
            >
              {tr("用检测结果填写")}
            </button>
          )}
        </div>
      )}
      {showProbe && observation && (
        <div className="exit-observation">
          <strong>
            {observation.country} · {observation.region} · {observation.city}
          </strong>
          <code>{observation.ip}</code>
          <small>
            {observation.country_code} ·{" "}
            {new Date(observation.checked_at).toLocaleTimeString(activeInterfaceLanguage())}
          </small>
        </div>
      )}
      <p className="footnote">
        {tr("出口规则按最终出口节点保存，切换节点时自动恢复；首次使用的节点检测后绑定。仅更换中转、重检或重启会保留该节点的基准。无法确认出口地区或超出保存范围时暂停外网，离线终端和文件仍可使用。")}
      </p>
      <p className="field-help">
        {tr("范围依据 IP 数据库的近似定位。后台约每 30 秒采样，不能代替代理自身的分流约束。")}
      </p>
    </>
  );
}
