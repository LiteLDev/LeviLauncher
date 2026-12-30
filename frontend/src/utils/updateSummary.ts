// Keep the popover short. The full release notes retain links and Markdown.
export function updateSummary(body: string): string[] {
  const lines: string[] = [];
  let inCode = false;
  for (const raw of body.split(/\r?\n/)) {
    const line = raw.trim();
    if (/^(```|~~~)/.test(line)) {
      inCode = !inCode;
      continue;
    }
    if (inCode || !line || /^(?:#{1,6}\s|[>|<]|!\[|[-=_*]{3,}$)/.test(line))
      continue;
    const text = line
      .replace(/^(?:[-*+•]|\d+[.)])\s+/, "")
      .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
      .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
      .replace(/(?:\*\*|__|`|~~)/g, "")
      .replace(/https?:\/\/\S+/g, "")
      .trim();
    if (
      !text ||
      /^(?:更新内容|更新日志|新功能|changelog|what.s changed|full changelog)[:：]?$/i.test(
        text,
      )
    )
      continue;
    lines.push(text);
    if (lines.length === 2) break;
  }
  return lines;
}
