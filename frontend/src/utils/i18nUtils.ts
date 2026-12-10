/**
 * Normalize language code to standard format used in the application.
 * e.g. "en-us" -> "en_US", "zh-cn" -> "zh_CN"
 */
export const normalizeLanguage = (lng: string): string => {
  if (!lng) return "en_US";
  const normalized = lng.trim().replace(/_/g, "-").toLowerCase();
  const aliases: Record<string, string> = {
    en: "en_US",
    "en-us": "en_US",
    zh: "zh_CN",
    "zh-cn": "zh_CN",
    "zh-hans": "zh_CN",
    "zh-hans-cn": "zh_CN",
    zhhk: "zh_HK",
    "zh-hk": "zh_HK",
    "zh-hant": "zh_HK",
    "zh-hant-hk": "zh_HK",
    "zh-tw": "zh_HK",
    ja: "ja_JP",
    "ja-jp": "ja_JP",
    ru: "ru_RU",
    "ru-ru": "ru_RU",
    ko: "ko_KR",
    "ko-kr": "ko_KR",
    fr: "fr_FR",
    "fr-fr": "fr_FR",
    de: "de_DE",
    "de-de": "de_DE",
    es: "es_ES",
    "es-es": "es_ES",
    pt: "pt_PT",
    "pt-pt": "pt_PT",
    it: "it_IT",
    "it-it": "it_IT",
    pl: "pl_PL",
    "pl-pl": "pl_PL",
    th: "th_TH",
    "th-th": "th_TH",
    ar: "ar_SA",
    "ar-sa": "ar_SA",
    bn: "bn_BD",
    "bn-bd": "bn_BD",
    "bn-in": "bn_BD",
    hi: "hi_IN",
    "hi-in": "hi_IN",
    id: "id_ID",
    in: "id_ID",
    "id-id": "id_ID",
    tr: "tr_TR",
    "tr-tr": "tr_TR",
    vi: "vi_VN",
    "vi-vn": "vi_VN",
  };

  return aliases[normalized] || aliases[normalized.split("-")[0]] || "en_US";
};

/**
 * Convert an app language code (e.g. "zh_CN") to a BCP 47 tag ("zh-CN") that
 * Intl / toLocaleString accept. Passing "zh_CN" directly throws a RangeError.
 */
export const toIntlLocale = (lng: string): string =>
  normalizeLanguage(lng).replace(/_/g, "-");
