import React, { useMemo } from "react";
import { Browser } from "@wailsio/runtime";

// Elements a description may not keep (with what is in them).
const DROPPED = new Set([
  "script",
  "style",
  "link",
  "meta",
  "base",
  "object",
  "embed",
  "applet",
  "form",
  "input",
  "button",
  "textarea",
  "select",
  "frame",
  "frameset",
  "template",
  "noscript",
]);

// Video hosts whose players a description may embed.
const EMBEDDABLE = /^https:\/\/(?:www\.)?(?:youtube\.com|youtube-nocookie\.com|player\.vimeo\.com)\//i;

const URL_ATTRIBUTES = new Set(["href", "src", "xlink:href", "action", "formaction", "poster", "srcset"]);

const safeUrl = (value: string) => !/^\s*(?:javascript|vbscript|data):/i.test(value) || /^\s*data:image\//i.test(value);

/**
 * sanitizeHtml keeps what a project description (CurseForge's HTML) may
 * show: no scripts, style sheets, forms, event handlers or script URLs; frames
 * only of video players.
 */
export const sanitizeHtml = (html: string): string => {
  if (typeof DOMParser === "undefined") return "";
  const doc = new DOMParser().parseFromString(String(html || ""), "text/html");
  const walk = (el: Element) => {
    for (const child of Array.from(el.children)) {
      const tag = child.tagName.toLowerCase();
      if (DROPPED.has(tag) || (tag === "iframe" && !EMBEDDABLE.test(child.getAttribute("src") || ""))) {
        child.remove();
        continue;
      }
      for (const attr of Array.from(child.attributes)) {
        const name = attr.name.toLowerCase();
        if (name.startsWith("on") || (URL_ATTRIBUTES.has(name) && !safeUrl(attr.value))) {
          child.removeAttribute(attr.name);
        }
      }
      if (tag === "iframe") {
        child.setAttribute("sandbox", "allow-scripts allow-same-origin allow-presentation");
      }
      walk(child);
    }
  };
  walk(doc.body);
  return doc.body.innerHTML;
};

/**
 * curseForgeLinkTarget is the page a link of a CurseForge description
 * opens: linkout redirects unwrapped, site paths on curseforge.com; "" for
 * an anchor or a link that is not http(s).
 */
export const curseForgeLinkTarget = (href: string): string => {
  let url = href;
  if (url.includes("linkout?remoteUrl=")) {
    const match = url.match(/remoteUrl=(.+)$/);
    if (match?.[1]) {
      try {
        url = decodeURIComponent(match[1]);
      } catch (err) {
        console.warn("Failed to decode remoteUrl", err);
      }
    }
  } else if (url.startsWith("/")) {
    url = "https://www.curseforge.com" + url;
  }
  if (/^https?%3a/i.test(url)) {
    try {
      url = decodeURIComponent(url);
    } catch (e) {
      console.warn("Failed to decode encoded URL", e);
    }
  }
  if (!url || url.startsWith("#")) return "";
  if (!/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(url)) url = "https://" + url;
  try {
    const parsed = new URL(url);
    if (["http:", "https:"].includes(parsed.protocol)) return parsed.toString();
    console.warn("Blocked opening non-http/https URL:", url);
  } catch (e) {
    console.warn("Invalid URL:", url, e);
  }
  return "";
};

/** The classes of a rendered HTML description. */
export const HTML_DESCRIPTION_CLASS =
  "prose dark:prose-invert max-w-none prose-img:rounded-xl prose-img:mx-auto prose-a:text-brand-600 dark:prose-a:text-brand-500";

/**
 * HtmlDescription shows a project description given as HTML (CurseForge's),
 * sanitized, its links opened in the browser.
 */
export const HtmlDescription: React.FC<{ html: string }> = ({ html }) => {
  const clean = useMemo(() => sanitizeHtml(html), [html]);
  return (
    <div
      dangerouslySetInnerHTML={{ __html: clean }}
      onClick={(e) => {
        const target = (e.target as HTMLElement).closest("a");
        const href = target?.getAttribute("href");
        if (!target || !href) return;
        e.preventDefault();
        const url = curseForgeLinkTarget(href);
        if (url) void Browser.OpenURL(url);
      }}
    />
  );
};
