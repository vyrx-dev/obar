/* OBAR wiki — small, dependency-free enhancements.
   Theme switching, mobile drawer, copy buttons, code colouring, TOC spy,
   module preview switching, and tabs. */
(function () {
  "use strict";

  var root = document.documentElement;

  /* ---------------------------------------------------------------- theme */
  var THEME_KEY = "obar-wiki-theme";

  function storedTheme() {
    try {
      return localStorage.getItem(THEME_KEY);
    } catch (err) {
      return null;
    }
  }

  function storeTheme(value) {
    try {
      localStorage.setItem(THEME_KEY, value);
    } catch (err) {
      /* Private mode: the choice simply does not persist. */
    }
  }

  var saved = storedTheme();
  if (saved === "light" || saved === "dark") {
    root.setAttribute("data-theme", saved);
  }

  function themeButtons() {
    return document.querySelectorAll("[data-theme-toggle]");
  }

  function syncThemeButtons() {
    var light = root.getAttribute("data-theme") === "light";
    themeButtons().forEach(function (button) {
      button.setAttribute("aria-pressed", light ? "true" : "false");
      button.setAttribute("aria-label", light ? "Switch to dark mode" : "Switch to light mode");
      button.setAttribute("title", light ? "Switch to dark mode" : "Switch to light mode");
    });
  }

  themeButtons().forEach(function (button) {
    button.addEventListener("click", function () {
      var next = root.getAttribute("data-theme") === "light" ? "dark" : "light";
      if (next === "dark") {
        root.removeAttribute("data-theme");
      } else {
        root.setAttribute("data-theme", "light");
      }
      storeTheme(next);
      syncThemeButtons();
    });
  });

  syncThemeButtons();

  /* ------------------------------------------------------- mobile drawer */
  var sidebar = document.getElementById("wiki-sidebar");
  var scrim = document.querySelector("[data-scrim]");
  var drawerButtons = document.querySelectorAll("[data-drawer-toggle]");
  var drawerClose = document.querySelector("[data-drawer-close]");
  var mobileQuery = window.matchMedia("(max-width: 940px)");

  function drawerOpen() {
    return sidebar && sidebar.classList.contains("is-open");
  }

  function setDrawer(open, restoreFocus) {
    if (!sidebar) return;

    if (open) {
      sidebar.inert = false;
    }

    sidebar.classList.toggle("is-open", open);
    if (scrim) scrim.hidden = !open;
    drawerButtons.forEach(function (button) {
      button.setAttribute("aria-expanded", open ? "true" : "false");
    });
    document.body.style.overflow = open ? "hidden" : "";

    if (open) {
      if (drawerClose) drawerClose.focus();
      return;
    }

    if (restoreFocus && mobileQuery.matches && drawerButtons.length) {
      drawerButtons[0].focus();
    }
    if (mobileQuery.matches) {
      sidebar.inert = true;
    }
  }

  function syncDrawerMode() {
    if (!sidebar) return;

    if (mobileQuery.matches) {
      if (!drawerOpen()) sidebar.inert = true;
      return;
    }

    sidebar.inert = false;
    if (drawerOpen()) {
      sidebar.classList.remove("is-open");
      if (scrim) scrim.hidden = true;
      document.body.style.overflow = "";
      drawerButtons.forEach(function (button) {
        button.setAttribute("aria-expanded", "false");
      });
    }
  }

  drawerButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      setDrawer(!drawerOpen(), true);
    });
  });

  if (scrim) {
    scrim.addEventListener("click", function () {
      setDrawer(false, true);
    });
  }

  if (drawerClose) {
    drawerClose.addEventListener("click", function () {
      setDrawer(false, true);
    });
  }

  if (sidebar) {
    sidebar.querySelectorAll("a").forEach(function (link) {
      link.addEventListener("click", function () {
        if (drawerOpen()) setDrawer(false, false);
      });
    });
  }

  window.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && drawerOpen()) {
      setDrawer(false, true);
    }
  });

  if (mobileQuery.addEventListener) {
    mobileQuery.addEventListener("change", syncDrawerMode);
  } else if (mobileQuery.addListener) {
    mobileQuery.addListener(syncDrawerMode);
  }
  syncDrawerMode();

  /* -------------------------------------------------- syntax colouring */
  var STRINGS = '"(?:\\\\.|[^"\\\\])*"|\'(?:\\\\.|[^\'\\\\])*\'|`[^`]*`';
  var BASH_COMMENT = "(?:^|[ \\t])#[^\\n]*";
  var SLASH_COMMENT = "//[^\\n]*";
  var HASH_COMMENT = "(?:^|[ \\t])#[^\\n]*";
  var SEMI_COMMENT = "(?:^|[ \\t])[;#][^\\n]*";

  var specs = {
    bash: {
      master: new RegExp("(" + BASH_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["\\$\\{?[A-Za-z_][A-Za-z0-9_]*\\}?", "o"],
        ["\\b(?:if|then|else|elif|fi|for|in|do|done|case|esac|while|until|function|export|local|source|return|set|echo|cd|sudo|nix|go|git|systemctl|mkdir|cp|mv|rm|chmod|chown|curl|wget|env|pkill|pgrep|mktemp)\\b", "k"],
        ["(?:^|[ \\t])--?[A-Za-z][A-Za-z0-9-]*", "o"],
        ["\\b(?:true|false)\\b", "n"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    json: {
      master: new RegExp("(" + STRINGS + ")", "gm"),
      json: true,
      inline: [
        ["\\b(?:true|false|null)\\b", "n"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    kdl: {
      master: new RegExp("(" + SLASH_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["\\b(?:true|false|null)\\b", "n"],
        ["\\b[A-Za-z][A-Za-z0-9_-]*(?==)", "attr"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    ini: {
      master: new RegExp("(" + SEMI_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["^[ \\t]*\\[[^\\]\\n]+\\]", "k"],
        ["^[ \\t]*[A-Za-z_][A-Za-z0-9_.-]*(?=[ \\t]*=)", "k"],
        ["\\b(?:true|false)\\b", "n"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    go: {
      master: new RegExp("(" + SLASH_COMMENT + "|/\\*[\\s\\S]*?\\*/)|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["\\b(?:package|import|func|return|if|else|for|range|switch|case|default|select|go|defer|chan|map|struct|interface|type|const|var|break|continue|fallthrough|goto)\\b", "k"],
        ["\\b(?:string|int|int32|int64|uint|uint32|uint64|bool|byte|rune|error|any|float64|time\\.Duration|context\\.Context)\\b", "t"],
        ["\\b(?:true|false|nil)\\b", "n"],
        ["\\b[A-Za-z_][A-Za-z0-9_]*(?=\\()", "f"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    udev: {
      master: new RegExp("(" + HASH_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["^[ \\t]*[A-Z][A-Z0-9_]*(?==)", "k"],
        ["(?:==|!=|\\+=|-=|:=)", "o"],
        ["\\b(?:true|false)\\b", "n"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    plain: {
      master: null,
      json: false,
      inline: []
    }
  };

  function escapeHTML(text) {
    return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }

  function span(cls, text) {
    return '<span class="tok-' + cls + '">' + escapeHTML(text) + "</span>";
  }

  function inlineTokens(text, lang) {
    var spec = specs[lang] || specs.plain;
    if (!spec.inline.length) return escapeHTML(text);
    var sources = spec.inline.map(function (rule) {
      return "(" + rule[0] + ")";
    });
    var combined = new RegExp(sources.join("|"), "gm");
    var out = "";
    var last = 0;
    var match;

    while ((match = combined.exec(text))) {
      out += escapeHTML(text.slice(last, match.index));
      var which = -1;
      for (var i = 1; i < match.length; i++) {
        if (match[i] !== undefined) {
          which = i - 1;
          break;
        }
      }
      if (which >= 0) {
        out += span(spec.inline[which][1], match[0]);
      } else {
        out += escapeHTML(match[0]);
      }
      last = combined.lastIndex;
      if (match[0] === "") combined.lastIndex += 1;
    }
    out += escapeHTML(text.slice(last));
    return out;
  }

  function colourise(raw, lang) {
    var spec = specs[lang] || specs.plain;
    if (!spec.master) return inlineTokens(raw, lang);

    var regex = spec.master;
    regex.lastIndex = 0;
    var out = "";
    var last = 0;
    var match;

    while ((match = regex.exec(raw))) {
      out += inlineTokens(raw.slice(last, match.index), lang);
      var token = match[0];
      var trimmed = token.replace(/^[ \t]+/, "");
      var isComment =
        trimmed.indexOf("#") === 0 ||
        trimmed.indexOf(";") === 0 ||
        trimmed.indexOf("//") === 0 ||
        trimmed.indexOf("/*") === 0;

      if (isComment) {
        out += span("c", token);
      } else if (spec.json && /^\s*:/.test(raw.slice(regex.lastIndex))) {
        out += span("k", token);
      } else {
        out += span("s", token);
      }
      last = regex.lastIndex;
      if (match[0] === "") regex.lastIndex += 1;
    }

    out += inlineTokens(raw.slice(last), lang);
    return out;
  }

  document.querySelectorAll(".code").forEach(function (block) {
    var code = block.querySelector("code");
    if (!code) return;
    var raw = code.textContent;
    var lang = (code.className.match(/language-([a-z0-9]+)/) || [])[1] || "plain";
    code.dataset.raw = raw;
    try {
      code.innerHTML = colourise(raw, lang);
    } catch (err) {
      code.textContent = raw;
    }

    var button = block.querySelector(".copy");
    if (!button) return;
    var label = button.querySelector("[data-copy-label]");
    var timer = null;

    function flash(text) {
      if (label) label.textContent = text;
      button.classList.add("copied");
      window.clearTimeout(timer);
      timer = window.setTimeout(function () {
        button.classList.remove("copied");
        if (label) label.textContent = "copy";
      }, 1300);
    }

    button.addEventListener("click", function () {
      function fallback() {
        var area = document.createElement("textarea");
        area.value = code.dataset.raw;
        area.setAttribute("readonly", "");
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.appendChild(area);
        area.select();
        try {
          document.execCommand("copy");
          flash("copied");
        } catch (err) {
          flash("select");
        }
        document.body.removeChild(area);
      }

      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(code.dataset.raw).then(function () {
          flash("copied");
        }, fallback);
      } else {
        fallback();
      }
    });
  });

  /* ------------------------------------------------------------- TOC spy */
  var tocLinks = Array.prototype.slice.call(
    document.querySelectorAll('.toc a[href^="#"]')
  );

  if (tocLinks.length) {
    var headingById = {};
    var headings = [];

    tocLinks.forEach(function (link) {
      var id = decodeURIComponent(link.getAttribute("href").slice(1));
      var heading = document.getElementById(id);
      if (!heading) return;
      headingById[id] = link;
      headings.push(heading);
    });

    var ticking = false;

    function markToc() {
      ticking = false;
      if (!headings.length) return;
      var line = window.scrollY + 110;
      var current = headings[0];

      for (var i = 0; i < headings.length; i++) {
        var top = headings[i].getBoundingClientRect().top + window.scrollY;
        if (top <= line) current = headings[i];
        else break;
      }

      var atBottom =
        window.innerHeight + window.scrollY >=
        document.documentElement.scrollHeight - 4;

      if (atBottom) current = headings[headings.length - 1];

      tocLinks.forEach(function (link) {
        link.classList.remove("active");
      });
      var active = headingById[current.id];
      if (active) active.classList.add("active");
    }

    function onScroll() {
      if (!ticking) {
        ticking = true;
        window.requestAnimationFrame(markToc);
      }
    }

    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    markToc();
  }

  /* --------------------------------------------------- module previews */
  var stage = document.querySelector("[data-stage]");

  if (stage) {
    var rows = Array.prototype.slice.call(document.querySelectorAll("[data-preview]"));
    var cards = Array.prototype.slice.call(stage.querySelectorAll("[data-preview-card]"));
    var simple = stage.querySelector("[data-preview-simple]");
    var simpleKicker = stage.querySelector("[data-simple-kicker]");
    var simpleTitle = stage.querySelector("[data-simple-title]");
    var simpleNote = stage.querySelector("[data-simple-note]");
    var stageLabel = stage.querySelector("[data-stage-label]");
    var stageSection = stage.querySelector("[data-stage-section]");
    var barModules = Array.prototype.slice.call(stage.querySelectorAll("[data-bar-module]"));

    function activatePreview(name, title, note) {
      var matched = false;

      cards.forEach(function (card) {
        var on = card.getAttribute("data-preview-card") === name;
        card.hidden = !on;
        if (on) matched = true;
      });

      if (simple) {
        simple.hidden = matched;
        if (!matched) {
          if (simpleKicker) simpleKicker.textContent = name;
          if (simpleTitle) simpleTitle.textContent = title || name;
          if (simpleNote) simpleNote.textContent = note || "";
        }
      }

      if (stageLabel) stageLabel.textContent = name;

      if (stageSection) {
        var activeRow = rows.filter(function (row) {
          return row.getAttribute("data-preview") === name;
        })[0];
        var tag = activeRow && activeRow.querySelector(".tag");
        stageSection.textContent = tag ? tag.textContent + " section" : "";
      }

      rows.forEach(function (row) {
        row.classList.toggle("is-active", row.getAttribute("data-preview") === name);
      });

      barModules.forEach(function (item) {
        item.classList.toggle("active", item.getAttribute("data-bar-module") === name);
      });
    }

    rows.forEach(function (row) {
      function show() {
        activatePreview(
          row.getAttribute("data-preview"),
          row.getAttribute("data-title"),
          row.getAttribute("data-note")
        );
      }
      row.addEventListener("mouseenter", show);
      row.addEventListener("focus", show);
      row.addEventListener("click", show);
    });

    var first =
      rows.filter(function (row) {
        return row.hasAttribute("data-preview-default");
      })[0] || rows[0];
    if (first) {
      activatePreview(
        first.getAttribute("data-preview"),
        first.getAttribute("data-title"),
        first.getAttribute("data-note")
      );
    }
  }

  /* --------------------------------------------------------------- tabs */
  document.querySelectorAll("[data-tabs]").forEach(function (group) {
    var tabs = Array.prototype.slice.call(group.querySelectorAll('[role="tab"]'));
    if (!tabs.length) return;

    function select(tab) {
      tabs.forEach(function (candidate) {
        var on = candidate === tab;
        candidate.setAttribute("aria-selected", on ? "true" : "false");
        candidate.setAttribute("tabindex", on ? "0" : "-1");
        var panel = document.getElementById(candidate.getAttribute("aria-controls"));
        if (panel) panel.hidden = !on;
      });
    }

    tabs.forEach(function (tab, index) {
      tab.addEventListener("click", function () {
        select(tab);
      });
      tab.addEventListener("keydown", function (event) {
        var next = null;
        if (event.key === "ArrowRight") next = tabs[(index + 1) % tabs.length];
        if (event.key === "ArrowLeft") next = tabs[(index - 1 + tabs.length) % tabs.length];
        if (event.key === "Home") next = tabs[0];
        if (event.key === "End") next = tabs[tabs.length - 1];
        if (next) {
          event.preventDefault();
          next.focus();
          select(next);
        }
      });
    });

    select(tabs[0]);
  });
})();
