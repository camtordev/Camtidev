import DOMPurify from "dompurify";
import MarkdownIt from "markdown-it";

// The agent answer is Markdown with HTML disabled; the result is sanitized again with DOMPurify,
// so no answer can run a script in the page (CA-AGE-10.1). markdown-it already refuses
// javascript:, vbscript: and data: links.
const md = new MarkdownIt({ html: false, linkify: false, typographer: false });

export function renderMarkdown(text: string): string {
  return DOMPurify.sanitize(md.render(text), {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ["style", "form", "input", "button", "img", "iframe"],
    FORBID_ATTR: ["style"],
  });
}
