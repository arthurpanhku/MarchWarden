// The site's own words, written here rather than parsed out of README.md.
//
// The previous version derived about thirty fields from the README's exact
// shape: ten headings in a fixed order, three numbered premises, three
// bullets, three '### N.' steps, four bullets in two particular sections. Any
// edit to the project's front page broke the build, so the README was being
// written to satisfy a parser. The README is for people reading the
// repository; this file is for people visiting the site.

type Pair = readonly [string, string];

export type SiteCopy = {
  title: string; description: string; brand: string; home: string; navLabel: string; start: string; boundary: string;
  hero: string; heroAccent: string; tagline: string; intro: string; requirements: string; artAlt: string;
  philosophyTitle: string; philosophyLead: string; philosophyPremises: Pair[]; philosophyGoals: Pair[];
  why: string; whyText: string; whyNote: string; keyFeatures: string[];
  featureTitle: string; features: Pair[]; workbench: string; evidenceTitle: string; evidenceNote: string;
  figureAlt: string; figureCaption: string;
  quickTitle: string; quickText: string; prompt: string; quickNote: string;
  stepsTitle: string; steps: Pair[];
  boundaryTitle: string; boundaries: Pair[];
  downloadTitle: string; downloadText: string; downloadNote: string; updateNote: string;
  buildNote: string;
  communityTitle: string; communityText: string; group: string; wechat: string;
  docsTitle: string; docs: { title: string; label: string; href: string }[];
  licenseTitle: string; licenseText: string; independent: string;
};

const repo = 'https://github.com/arthurpanhku/MarchWarden';
// One line from nothing to an app that opens: the build signs ad hoc, and a
// locally built app is not quarantined, so it needs no developer certificate.
export const buildCommand = 'git clone https://github.com/arthurpanhku/MarchWarden.git && cd MarchWarden && bash scripts/build-app.sh --install';
const doc = (path: string) => `${repo}/blob/main/${path}`;

export const siteCopy: Record<'en' | 'zh', SiteCopy> = {
  en: {
    title: 'MarchWarden — an auditable environment for running AI agents under network control',
    description:
      'MarchWarden runs an AI coding agent in a Debian environment on your own machine and takes over the one thing isolation leaves open: where its traffic may go, and whether you can prove afterwards what left.',
    brand: 'MarchWarden', home: 'MarchWarden', navLabel: 'Site', start: 'Install', boundary: 'Know these boundaries',
    hero: 'Let the agent run.', heroAccent: 'Keep the receipts.',
    tagline: 'An open-source, auditable environment for running AI agents under network control.',
    intro:
      'An agent reads your repository, installs packages, runs commands and fetches pages. Any of those can carry an instruction you did not write — and the agent acts on it with the permissions and the network you gave it.',
    requirements: 'macOS · Windows · Linux', artAlt: 'The MarchWarden mascot, in front of a boundary with a single gate',
    philosophyTitle: 'Three ideas',
    philosophyLead:
      'Isolation alone does not fix this. The damaging cases happen through access the agent was supposed to have, so a domain allowlist does not stop them either: github.com has to be on the list.',
    philosophyPremises: [
      ['The boundary is closed until it is earned.',
       'External networking starts off and stays off. It opens only when a complete set of checks has passed, each with recorded evidence, and closes again unless that proof keeps being renewed. There is no direct-connection fallback: if the route fails, traffic stops rather than leaking.'],
      ['Capability comes through a declared door.',
       'The agent reaches your computer through a bridge on loopback that requires a token. Each plugin declares what it needs — files, commands, screen, input, network — and calls can be approved before they run.'],
      ['Every authorized run leaves a record.',
       'Going online produces a report: a policy version, the run it belongs to, a fingerprint of the configuration it was granted under, and per-check evidence with timestamps. It expires.'],
    ],
    philosophyGoals: [
      ['Works on the first run', 'No proxy node to supply. A new environment leaves on your own network, confined by the allowlist.'],
      ['Off your machine by default', 'Connections back to the host, to your LAN, or to other environments are refused unless you allow them.'],
      ['Nothing vendor-specific in the boundary', 'The gate, the allowlist and the report do not care which agent is running inside.'],
    ],
    why: 'Why a gate and not a wall',
    whyText:
      'A prompt injected into a pull-request title, a dependency README or a fetched page can tell an agent to push your source tree somewhere. The traffic looks ordinary, because it is: the destination is on the list.',
    whyNote:
      'Checks report the current configuration and sampled evidence. They do not guarantee any outcome with a third-party service, and they do not replace a full virtualization security audit.',
    keyFeatures: [
      'External networking off until the checks pass, and off again when the lease lapses',
      'Public UDP, IPv6 and ICMP have no path out',
      'Denials are counted, and the configuration fingerprint revokes a grant the moment it changes',
      'Diagnostics are redacted before they leave the machine',
    ],
    featureTitle: 'What it does',
    features: [
      ['A real Linux environment', 'One Debian 13 image on macOS, Windows and Linux. Terminal, browser, editor and the agent in a single workbench.'],
      ['Egress by policy', 'An allowlist of networks, hosts and domains. Anything unlisted is refused.'],
      ['Shares only what you open', 'The project folders you choose. Host SSH keys, browser profile and shell history are not imported.'],
      ['Host capability behind consent', 'Writes to files your machine executes on its own are held for confirmation.'],
    ],
    workbench: 'One workbench',
    figureAlt: 'The MarchWarden workbench showing the gate record: a Refused table listing three destinations with the rule that stopped each one, and an Allowed table listing the destinations the environment reached.',
    figureCaption: 'The gate keeps what it refused and, when asked to, where the environment did go. Each row names the rule that decided it.',
    evidenceTitle: 'Evidence, not a screenshot',
    evidenceNote:
      'The report is meant to be the artifact you hand an auditor, not a picture of a settings page.',
    quickTitle: 'Install',
    quickText: 'Build from source. Go 1.26 and Node 24; the workbench build needs uv.',
    prompt: 'make\nwarden init\nwarden check',
    quickNote:
      'Configuration lives at ~/.warden/config.json; override it with WARDEN_CONFIG. Run warden with no arguments for the command overview.',
    stepsTitle: 'First run',
    steps: [
      ['Create a profile', 'warden init writes a configuration with direct egress, so there is nothing else to supply.'],
      ['Check the path', 'warden check verifies that traffic leaves the way the configuration says, with no proxy fallback.'],
      ['Start the environment', 'The gate stays closed until the boundary checks pass, then holds open on a short lease.'],
    ],
    boundaryTitle: 'Know these boundaries',
    boundaries: [
      ['Shared projects are your real files', 'Edits and deletions change them on your machine, Git operations included. Use version control.'],
      ['One environment per profile', 'Projects in a profile share its tools, accounts and filesystem. They are not isolated from each other.'],
      ['Checks are evidence, not a guarantee', 'They report the current configuration and sampled observations.'],
      ['Independent project', 'MarchWarden drives Claude Code and Claude Desktop, products of Anthropic. It is a community project with no affiliation to Anthropic.'],
    ],
    downloadTitle: 'Download',
    downloadText: 'Linux installs from a package. macOS and Windows have no signed installer yet, so build those yourself — one line:',
    buildNote: 'Installs Warden.app into ~/Applications. A locally built app is not quarantined, so it opens without a developer certificate. Needs Go, Node.js, uv and the Xcode command line tools; the script says what is missing. Linux and Windows build from the same repository.',
    downloadNote: 'macOS 14+ (Apple Silicon and Intel) · Windows 10 22H2 / 11 x64 · Debian 12 / Ubuntu 22.04 / 24.04 x86_64. Windows ARM64 is not supported.',
    updateNote: 'Signed macOS and Windows packages need developer certificates this project does not have yet.',
    communityTitle: 'Contributing',
    communityText:
      'Issues and pull requests are welcome. NEUTRALIZATION-PLAN.md carries what is being changed and why, including the parts that are deliberately left out.',
    group: '', wechat: '',
    docsTitle: 'Documentation',
    docs: [
      { title: 'Start here', label: 'Getting started', href: doc('docs/getting-started.md') },
      { title: 'Network and egress', label: 'Network guide', href: doc('docs/guide/network.md') },
      { title: 'Plugins', label: 'Plugin guide', href: doc('docs/guide/plugins.md') },
      { title: 'Guest environment', label: 'Guest systems', href: doc('docs/guide/guest-systems.md') },
      { title: 'When something breaks', label: 'Troubleshooting', href: doc('docs/troubleshooting.md') },
      { title: 'What is changing', label: 'Neutralization plan', href: doc('NEUTRALIZATION-PLAN.md') },
    ],
    licenseTitle: 'License and attribution',
    licenseText:
      'MIT. MarchWarden derives from Claude Cage, which derives from agent-vm; both copyright lines are retained. Bundled components keep their own licenses — Mihomo ships as a separate executable under GPL-3.0.',
    independent:
      'MarchWarden is an independent community project. It is not affiliated with, endorsed by, or sponsored by Anthropic.',
  },
  zh: {
    title: 'MarchWarden 关令 — 在网络管控下运行 AI 代理的可审计环境',
    description:
      'MarchWarden（中文名「关令」，守关的职司）在你自己的电脑上用一套 Debian 环境运行 AI 编码代理，并接管隔离本身解决不了的那件事：它的流量可以去哪里，以及事后能不能证明走出去的是什么。',
    brand: 'MarchWarden 关令', home: 'MarchWarden 关令', navLabel: '站内导航', start: '安装', boundary: '请先了解这些边界',
    hero: '放手让代理跑。', heroAccent: '留下可查的凭据。',
    tagline: '开源、可审计、在网络管控下运行 AI 代理的环境。',
    intro:
      '代理会读你的仓库、装依赖、执行命令、抓取网页。其中任何一步都可能夹带一条不是你写的指令——而代理会带着你给它的权限和网络去执行。',
    requirements: 'macOS · Windows · Linux', artAlt: '薇登：MarchWarden 的拟人形象，身后是只留一道闸口的边界',
    philosophyTitle: '三个想法',
    philosophyLead:
      '光靠隔离解决不了。真正造成损害的情形，走的恰恰是代理本该拥有的访问权，所以域名白名单也拦不住——github.com 必须在名单上。',
    philosophyPremises: [
      ['边界默认关闭，放行要靠挣。',
       '外网一开始就是关的，而且保持关闭。只有当一整套检查全部通过、每项都留有证据时才打开，并且除非这份证明持续续期，否则会自行关上。没有直连回退：路径不通时流量停止，而不是漏出去。'],
      ['能力从申报过的门进来，不是墙上的洞。',
       '代理通过一座只监听回环、需要令牌的桥访问你的电脑。每个插件申报自己需要什么——文件、命令、屏幕、输入、网络——调用可以在执行前逐一确认。'],
      ['每次放行都留下一份可查的记录。',
       '联网会产出一份报告：策略版本、所属的这次运行、被授权时的配置指纹，以及带时间戳的逐项证据。它会过期。'],
    ],
    philosophyGoals: [
      ['装完就能用', '不需要提供任何代理节点。新环境经本机网络出网，去向由允许清单裁决。'],
      ['默认碰不到你的机器', '回连宿主机、局域网或其他环境的连接一律拒绝，除非你明确放行。'],
      ['边界里没有厂商特定的东西', '门禁、允许清单和报告，都不关心里面跑的是哪一家的代理。'],
    ],
    why: '为什么是门禁，不是围墙',
    whyText:
      '一条注入在 PR 标题、依赖的 README 或所抓网页里的指令，可以让代理把你的源码推到别处。这类流量看起来很正常——因为它确实正常：目标就在名单上。',
    whyNote:
      '检查反映的是当前配置与采样证据。它不保证第三方服务那边的任何结果，也不能替代完整的虚拟化安全审计。',
    keyFeatures: [
      '检查通过前外网关闭，租约失效后重新关闭',
      '客机到公网的 UDP、IPv6 和 ICMP 都没有出路',
      '拒绝次数会被计数，配置指纹一变即刻撤销授权',
      '诊断信息在离开本机前先脱敏',
    ],
    featureTitle: '它做什么',
    features: [
      ['真正的 Linux 环境', 'macOS、Windows、Linux 上同一套 Debian 13。终端、浏览器、编辑器和代理在同一个工作台里。'],
      ['按策略管出网', '网段、主机和域名的允许清单。清单之外一律拒绝。'],
      ['只共享你打开的', '只有你选的项目目录。宿主机的 SSH 密钥、浏览器资料和命令历史不会被带进去。'],
      ['宿主能力需经同意', '对你的机器会自行执行的那些文件的写入，会先等你确认。'],
    ],
    workbench: '一个工作台',
    figureAlt: 'MarchWarden 工作台的门禁记录：已拒绝的表格列出三个去向和拦下它们的规则，已放行的表格列出环境去过的地方。',
    figureCaption: '门禁留下它拦下的去向；开启记录后，也留下环境去过的地方。每一行都写明是哪条规则决定的。',
    evidenceTitle: '证据，不是截图',
    evidenceNote: '这份报告的用途，是交给审计的那份材料，而不是一张设置页的截图。',
    quickTitle: '安装',
    quickText: '从源码构建。需要 Go 1.26 与 Node 24，工作台构建还需要 uv。',
    prompt: 'make\nwarden init\nwarden check',
    quickNote:
      '配置位于 ~/.warden/config.json，可用 WARDEN_CONFIG 覆盖。不带参数运行 warden 可看命令总览。',
    stepsTitle: '第一次运行',
    steps: [
      ['创建配置', 'warden init 写出的配置默认是直连出口，没有别的东西要你提供。'],
      ['验证路径', 'warden check 确认流量确实按配置所说的方式出去，没有代理回退。'],
      ['启动环境', '边界检查通过前门禁保持关闭，通过后以短租约维持打开。'],
    ],
    boundaryTitle: '请先了解这些边界',
    boundaries: [
      ['共享的项目就是你的真实文件', '里面的修改和删除会直接改到你机器上，包括 Git 操作。请用版本控制。'],
      ['一个配置一套环境', '同一配置下的项目共用它的工具、账号和文件系统，彼此之间并不隔离。'],
      ['检查是证据，不是保证', '它反映的是当前配置与采样观测。'],
      ['独立项目', 'MarchWarden 驱动 Anthropic 的 Claude Code 与 Claude Desktop，本身是独立的社区项目，与 Anthropic 无从属关系。'],
    ],
    downloadTitle: '下载',
    downloadText: 'Linux 有安装包可装。macOS 与 Windows 还没有签名的安装包，自己构建即可，一行命令：',
    buildNote: '会把 Warden.app 装到 ~/Applications。本地构建的应用不带隔离属性，不需要开发者证书就能打开。需要 Go、Node.js、uv 和 Xcode 命令行工具，脚本会指出缺哪个。Linux 与 Windows 从同一份源码构建。',
    downloadNote: 'macOS 14+（Apple Silicon 与 Intel）· Windows 10 22H2 / 11 x64 · Debian 12 / Ubuntu 22.04 / 24.04 x86_64。不支持 Windows ARM64。',
    updateNote: '签名的 macOS 与 Windows 安装包需要开发者证书，本项目目前还没有。',
    communityTitle: '参与',
    communityText:
      '欢迎提 issue 和 PR。NEUTRALIZATION-PLAN.md 记录了正在改什么、为什么改，也包括有意不做的部分。',
    group: '', wechat: '',
    docsTitle: '文档',
    docs: [
      { title: '从这里开始', label: '快速上手', href: doc('docs/getting-started.md') },
      { title: '网络与出口', label: '网络指南', href: doc('docs/guide/network.md') },
      { title: '插件', label: '插件指南', href: doc('docs/guide/plugins.md') },
      { title: '客机环境', label: '客机系统', href: doc('docs/guide/guest-systems.md') },
      { title: '出问题时', label: '故障排查', href: doc('docs/troubleshooting.md') },
      { title: '正在改什么', label: '中性化计划', href: doc('NEUTRALIZATION-PLAN.md') },
    ],
    licenseTitle: '许可与署名',
    licenseText:
      'MIT。MarchWarden 派生自 Claude Cage，后者派生自 agent-vm，两份版权声明均予保留。随附组件各自保留其许可——Mihomo 以独立可执行文件形式随附，遵循 GPL-3.0。',
    independent:
      'MarchWarden 是独立的社区项目，与 Anthropic 无从属关系，未获其背书或赞助。',
  },
};
