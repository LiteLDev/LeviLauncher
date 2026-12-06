import i18next from "i18next";
import { toIntlLocale } from "@/utils/i18nUtils";

/**
 * The current UI language as a BCP 47 tag (e.g. "zh-CN"), for Intl / toLocale*
 * formatting. The Traditional Chinese translation (zh_HK) is written in Taiwan
 * usage, so its numbers and dates are formatted as zh-TW: "5.6萬" rather than
 * Hong Kong's "55.9K", "3 天前" rather than "3 日前".
 */
export const getIntlLocale = (): string => {
  const tag = toIntlLocale(i18next.resolvedLanguage || i18next.language || "");
  return tag === "zh-HK" ? "zh-TW" : tag;
};
