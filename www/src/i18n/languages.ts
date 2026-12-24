// The languages this project actually maintains. The first entry is served at
// the site root; the rest get /<code>/. Adding one means adding its copy to
// copy.ts — the site no longer derives any of this from a README, so a
// language is present only when someone has written it.
export const languages = [
  {
    code: 'en', name: 'English', short: 'EN', lang: 'en', dir: 'ltr',
    localBuildLabel: 'Build it yourself', buildGuideLabel: 'Build instructions',
    languageLabel: 'Language', downloadLabel: 'Download', platformLabel: 'Choose a platform', closeLabel: 'Close', installGuideLabel: 'Install guide', unavailableLabel: 'No published package yet', unsignedLabel: 'Preview · unsigned',
    checksLabel: 'Network and isolation checks', communityCheckLabel: 'Community browser check',
    firstLookLabel: 'First launch', releaseNotesLabel: 'Release notes and checksums', issuesLabel: 'Report an issue',
  },
  {
    code: 'zh', name: '简体中文', short: '中文', lang: 'zh-CN', dir: 'ltr',
    localBuildLabel: '本地自行构建', buildGuideLabel: '构建说明',
    languageLabel: '语言', downloadLabel: '下载应用', platformLabel: '选择下载平台', closeLabel: '关闭', installGuideLabel: '安装说明', unavailableLabel: '尚无公开安装包', unsignedLabel: '预览版 · 未签名',
    checksLabel: '网络与隔离检查', communityCheckLabel: '社区浏览器检查',
    firstLookLabel: '首次启动界面', releaseNotesLabel: '版本说明与校验文件', issuesLabel: '问题反馈',
  },
] as const;

export type WardenLocale = typeof languages[number]['code'];
