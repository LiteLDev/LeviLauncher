import React, { useMemo } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeRaw from "rehype-raw";
import rehypeSanitize from "rehype-sanitize";
import rehypeSlug from "rehype-slug";
import { Browser } from "@wailsio/runtime";
import { shouldDisableAnimations } from "@/hooks/useAnimations";
import { cn } from "@/utils/cn";

/** The GitHub repository a README's relative links and images are in. */
export type GithubRepoRef = {
  owner: string;
  repo: string;
};

/** githubRepoRefOf is the repository of a github.com URL, or null. */
export const githubRepoRefOf = (projectUrl?: string | null): GithubRepoRef | null => {
  if (!projectUrl) return null;
  try {
    const url = new URL(projectUrl);
    if (url.hostname !== "github.com") return null;
    const [owner, repo] = url.pathname.split("/").filter(Boolean);
    if (!owner || !repo) return null;
    return { owner, repo: repo.replace(/\.git$/i, "") };
  } catch {
    return null;
  }
};

const hasUrlScheme = (value: string): boolean =>
  /^[a-zA-Z][a-zA-Z\d+.-]*:/.test(value);

const resolveMarkdownUrl = (
  rawUrl: string | undefined,
  repoRef: GithubRepoRef | null,
  target: "link" | "image",
): string => {
  const raw = String(rawUrl || "").trim();
  if (!raw) return "";
  if (raw.startsWith("#")) return raw;
  if (raw.startsWith("//")) return `https:${raw}`;
  if (hasUrlScheme(raw)) return raw;
  if (!repoRef) return raw;

  const root = target === "image" ? "raw.githubusercontent.com" : "github.com";
  const type = target === "image" ? "HEAD" : "blob/HEAD";
  const base = `https://${root}/${repoRef.owner}/${repoRef.repo}/${type}/`;
  const normalized = raw.startsWith("/") ? raw.slice(1) : raw;

  try {
    return new URL(normalized, base).toString();
  } catch {
    return raw;
  }
};

const isBadgeImage = (src: string): boolean =>
  /(?:^|\/\/)img\.shields\.io\//i.test(src);

const slugifyHeading = (value: string): string => {
  const slug = value
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s+/g, "-")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "");
  return slug || "section";
};

const decodeHash = (href: string): string => {
  const raw = href.startsWith("#") ? href.slice(1) : href;
  try {
    return decodeURIComponent(raw).trim();
  } catch {
    return raw.trim();
  }
};

const isOpenableExternalUrl = (href: string): boolean => {
  try {
    const parsed = new URL(href);
    return (
      parsed.protocol === "http:" ||
      parsed.protocol === "https:" ||
      parsed.protocol === "mailto:"
    );
  } catch {
    return false;
  }
};

/** The classes of a rendered README or description. */
export const README_PROSE_CLASS =
  "prose dark:prose-invert max-w-none min-w-0 break-words prose-pre:max-w-full prose-pre:overflow-x-auto [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto";

/**
 * MarkdownReadme renders a README: GitHub-flavoured, its raw HTML
 * sanitized, relative links and images resolved in repoRef, links to
 * headings scrolled to in scrollContainerRef, other links opened in the
 * browser.
 */
export const MarkdownReadme: React.FC<{
  content: string;
  repoRef?: GithubRepoRef | null;
  scrollContainerRef?: React.RefObject<HTMLElement | null>;
}> = ({ content, repoRef = null, scrollContainerRef }) => {
  const components = useMemo<Components>(() => {
    return {
      img: ({ src, alt, className, node: _node, ...props }) => {
        const resolvedSrc = resolveMarkdownUrl(src, repoRef, "image");
        const badge = isBadgeImage(resolvedSrc);
        return (
          <img
            {...props}
            src={resolvedSrc}
            alt={alt || ""}
            loading="lazy"
            className={cn(
              className,
              "max-w-full h-auto",
              badge
                ? "!inline-block !align-middle !my-0 !mx-0 !rounded-none"
                : "inline-block align-middle rounded-lg",
            )}
          />
        );
      },
      a: ({ href, children, className, node: _node, ...props }) => {
        const resolvedHref = resolveMarkdownUrl(href, repoRef, "link");
        const isHashAnchor = resolvedHref.startsWith("#");
        return (
          <a
            {...props}
            href={resolvedHref || href}
            target={isHashAnchor ? undefined : "_blank"}
            rel={isHashAnchor ? undefined : "noreferrer"}
            className={cn(className, "text-brand-600 dark:text-brand-500")}
            onClick={(event) => {
              if (!resolvedHref) return;
              if (isHashAnchor) {
                event.preventDefault();
                const anchor = decodeHash(resolvedHref);
                if (!anchor) return;

                const candidates = [
                  anchor,
                  anchor.toLowerCase(),
                  slugifyHeading(anchor),
                ];
                for (const candidate of candidates) {
                  const target = scrollContainerRef?.current?.querySelector(
                    `[id="${CSS.escape(candidate)}"], [id="${CSS.escape(`user-content-${candidate}`)}"]`,
                  );
                  if (!(target instanceof HTMLElement)) continue;
                  target.scrollIntoView({
                    behavior: shouldDisableAnimations() ? "auto" : "smooth",
                    block: "start",
                  });
                  break;
                }
                return;
              }

              if (!isOpenableExternalUrl(resolvedHref)) return;
              event.preventDefault();
              Browser.OpenURL(resolvedHref);
            }}
          >
            {children}
          </a>
        );
      },
    };
  }, [repoRef, scrollContainerRef]);

  return (
    <ReactMarkdown
      remarkPlugins={[remarkGfm]}
      rehypePlugins={[rehypeRaw, rehypeSlug, rehypeSanitize]}
      components={components}
    >
      {content}
    </ReactMarkdown>
  );
};
