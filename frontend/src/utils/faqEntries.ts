// Deep links into the LeviMC FAQ (https://levimc.org/faq/), one entry per
// question the launcher refers to. The site generates anchors from each
// language's question text, so each language has its own anchor; the
// questions are in the same order on every language's page.
//
// Checked against the FAQ pages under faq/play/windows/ on 2026-12-03;
// refresh when the FAQ changes. A topic the FAQ no longer answers is null
// and links to the FAQ index instead of an anchor that no longer exists.

export type FaqLanguage = "en" | "zh-Hans" | "zh-Hant";

export type FaqEntry = { section: "errors" | "install" | "usage" } & Record<FaqLanguage, string>;

export const FAQ_ENTRIES = {
  crash_logs: {
    section: "errors",
    "en": "where-do-i-find-the-crash-logs-after-the-game-crashes-in-levilauncher-pc",
    "zh-Hans": "levilauncher-pc-游戏崩溃后-崩溃日志在哪里找",
    "zh-Hant": "levilauncher-pc-遊戲崩潰後-崩潰日誌在哪裡找",
  },
  slow_download: {
    section: "install",
    "en": "downloading-a-minecraft-version-in-the-pc-version-of-levilauncher-is-very-slow-do-i-need-a-proxy",
    "zh-Hans": "在-pc-版-levilauncher-里下载-minecraft-版本很慢-必须挂代理吗",
    "zh-Hant": "在-pc-版-levilauncher-裡下載-minecraft-版本很慢-必須掛代理嗎",
  },
  license_not_entitled: {
    section: "install",
    "en": "levilauncher-windows-says-the-current-account-has-no-license-for-this-version-err-license-not-entitled-when-downloading-or-installing-a-game-version-what-should-i-do",
    "zh-Hans": "levilauncher-windows-下载-安装游戏版本时提示-当前账户没有此版本的授权-err-license-not-entitled-怎么办",
    "zh-Hant": "levilauncher-windows-下載-安裝遊戲版本時提示-當前賬戶沒有此版本的授權-err-license-not-entitled-怎麼辦",
  },
  switch_account: {
    section: "usage",
    "en": "why-can-t-i-sign-in-or-switch-accounts",
    "zh-Hans": "为什么我无法登录-切换账号",
    "zh-Hant": "為什麼我無法登錄-切換賬號",
  },
  download_no_progress: {
    section: "usage",
    "en": "levilauncher-shows-no-progress-when-downloading-a-game-version-and-nothing-happens-for-a-long-time-is-it-stuck",
    "zh-Hans": "levilauncher-下载游戏版本时看不到进度、长时间没反应-是卡死了吗",
    "zh-Hant": "levilauncher-下載遊戲版本時看不到進度、長時間沒反應-是卡死了嗎",
  },
  need_license: {
    section: "usage",
    "en": "do-i-need-a-licensed-minecraft-bedrock-edition-to-use-levilauncher-can-i-use-it-offline-or-without-buying-the-game",
    "zh-Hans": "使用-levilauncher-必须拥有正版-minecraft-基岩版吗-能否离线-不买正版使用",
    "zh-Hant": "使用-levilauncher-必須擁有正版-minecraft-基岩版嗎-能否離線-不買正版使用",
  },
  register: {
    section: "usage",
    "en": "can-a-minecraft-instance-installed-by-levilauncher-be-registered-with-the-system-so-it-appears-in-the-start-menu-and-launches-directly-or-can-i-create-a-shortcut",
    "zh-Hans": "levilauncher-安装的-minecraft-实例能否注册到系统、出现在开始菜单里直接启动-或者创建快捷方式",
    "zh-Hant": "levilauncher-安裝的-minecraft-實例能否註冊到系統、出現在開始菜單裡直接啟動-或者創建快捷方式",
  },
  // No longer answered by the FAQ.
  launch_game: null,
  gaming_services: null,
  install_crash: null,
  missing_dll: null,
  download_failing: null,
  pkg_install_failed: null,
  missing_components: null,
  non_ascii_path: null,
  uwp_support: null,
  greyed_out: null,
  windows_update: null,
  ll_unsupported: null,
} satisfies Record<string, FaqEntry | null>;

export type FaqId = keyof typeof FAQ_ENTRIES;
