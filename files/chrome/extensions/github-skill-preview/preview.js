(() => {
  // Keep GitHub's Markdown structure, without importing active content,
  // styles, page IDs, event handlers, or anything that loads remote media.
  const allowed = new Set((
    "a b blockquote br code dd del details div dl dt em h1 h2 h3 h4 h5 h6 hr " +
    "i kbd li mark ol p pre s span strong sub summary sup table tbody td th thead tr ul"
  ).split(" "));

  function copyMarkdown(source, target, file) {
    for (const node of source.childNodes) {
      if (node.nodeType === Node.TEXT_NODE) {
        target.append(node.data);
        continue;
      }
      const tag = node.localName;
      if (tag === "img") {
        target.append(node.getAttribute("alt") || "");
      } else if (tag === "markdown-accessiblity-table" || tag === "markdown-accessibility-table") {
        copyMarkdown(node, target, file);
      } else if (allowed.has(tag)) {
        const element = document.createElement(tag);
        if (tag === "a" && node.hasAttribute("href")) {
          const url = URL.parse(node.getAttribute("href"), file);
          if (url && ["https:", "http:"].includes(url.protocol)) {
            element.href = url.href;
            element.rel = "noreferrer";
          }
        }
        if (tag === "ol" && node.hasAttribute("start")) element.start = node.start;
        copyMarkdown(node, element, file);
        target.append(element);
      }
    }
  }

  async function preview(file, signal) {
    const response = await fetch(file, { mode: "same-origin", redirect: "error", signal });
    if (!response.ok) return;

    // A template stays inert while we select just the rendered file.
    const template = document.createElement("template");
    template.innerHTML = await response.text();
    const markdown = template.content.querySelector("article.markdown-body");
    if (!markdown) return;

    const panel = document.createElement("section");
    panel.id = "github-skill-preview";
    panel.className = "border rounded-2 mt-3";
    const header = document.createElement("h2");
    header.className = "f5 p-3 border-bottom";
    const link = document.createElement("a");
    link.className = "Link--primary";
    link.href = file;
    link.textContent = "SKILL.md";
    header.append(link);
    const article = document.createElement("article");
    article.className = "markdown-body entry-content container-lg p-4";
    copyMarkdown(markdown, article, file);
    panel.append(header, article);
    return panel;
  }

  function findSkill() {
    const path = location.pathname.replace(/\/$/, "");
    const tree = /^\/([^/]+\/[^/]+)\/tree\/(.+)$/.exec(path);
    if (!tree) return;
    const directory = document.querySelector('[data-testid="directory-content"]');
    const link = directory?.querySelector('a[title="SKILL.md"]');
    if (!link || document.querySelector("#readme")) return;
    if (directory.querySelector('a[title^="README." i], a[title="README" i]')) return;

    // During navigation the listing can still belong to the previous folder.
    const file = `${location.origin}/${tree[1]}/blob/${tree[2]}/SKILL.md`;
    if (link.href === file) return { directory, file };
  }

  // GitHub can replace the listing without loading a new document.
  let current;
  function refresh() {
    const skill = findSkill();
    if (skill && current?.file === skill.file) {
      if (current.panel && skill.directory.nextElementSibling !== current.panel) {
        skill.directory.after(current.panel);
      }
      return;
    }
    current?.controller.abort();
    current?.panel?.remove();
    current = undefined;
    if (!skill) return;

    const controller = new AbortController();
    current = { file: skill.file, controller };
    preview(skill.file, controller.signal).then(panel => {
      if (!panel || controller.signal.aborted) return;
      current.panel = panel;
      refresh();
    }).catch(error => {
      if (!controller.signal.aborted) console.debug("SKILL.md preview unavailable", error);
    });
  }

  let scheduled = false;
  function scheduleRefresh() {
    if (scheduled) return;
    scheduled = true;
    requestAnimationFrame(() => {
      scheduled = false;
      refresh();
    });
  }
  new MutationObserver(scheduleRefresh).observe(document.body, { childList: true, subtree: true });
  window.navigation.addEventListener("currententrychange", scheduleRefresh);
  refresh();
})();
