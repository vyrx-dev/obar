/* OBAR wiki: small, dependency-free enhancements.
   Theme switching, mobile drawer, copy buttons, code colouring, TOC spy,
   module preview switching, tabs, and sponsorship UI. */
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
  var overlayState = { drawer: false, modal: false };

  function syncScrollLock() {
    var locked = overlayState.drawer || overlayState.modal;
    document.body.style.overflow = locked ? "hidden" : "";
  }

  function setPageInert(selector, on) {
    var element = document.querySelector(selector);
    if (!element) return;
    element.inert = !!on;
    if (on) {
      element.setAttribute("aria-hidden", "true");
    } else {
      element.removeAttribute("aria-hidden");
    }
  }

  function syncInertState() {
    var drawer = drawerOpen();
    var modal = overlayState.modal;
    var pageBlocked = drawer || modal;

    [".skip", ".topbar", "main", ".toc", ".site-footer"].forEach(function (selector) {
      setPageInert(selector, pageBlocked);
    });
    setPageInert(".sponsor-prompt", pageBlocked);
    setPageInert(".scrim", modal);

    if (sidebar) {
      var sidebarBlocked = modal || (mobileQuery.matches && !drawer);
      sidebar.inert = sidebarBlocked;
      if (sidebarBlocked) {
        sidebar.setAttribute("aria-hidden", "true");
      } else {
        sidebar.removeAttribute("aria-hidden");
      }
    }
  }

  function drawerOpen() {
    return sidebar && sidebar.classList.contains("is-open");
  }

  function setDrawer(open, restoreFocus) {
    if (!sidebar) return;

    sidebar.classList.toggle("is-open", open);
    if (scrim) scrim.hidden = !open;
    drawerButtons.forEach(function (button) {
      button.setAttribute("aria-expanded", open ? "true" : "false");
    });
    overlayState.drawer = open;
    syncScrollLock();
    syncInertState();

    if (open) {
      sponsorPromptElapsed = 0;
      hideSponsorPrompt(false);
      if (drawerClose) drawerClose.focus();
      return;
    }

    if (restoreFocus && mobileQuery.matches && drawerButtons.length) {
      drawerButtons[0].focus();
    }
  }

  function syncDrawerMode() {
    if (!sidebar) return;

    overlayState.drawer = drawerOpen();

    if (mobileQuery.matches) {
      syncScrollLock();
      syncInertState();
      return;
    }

    if (drawerOpen()) {
      sidebar.classList.remove("is-open");
      if (scrim) scrim.hidden = true;
      overlayState.drawer = false;
      drawerButtons.forEach(function (button) {
        button.setAttribute("aria-expanded", "false");
      });
    }
    syncScrollLock();
    syncInertState();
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
    if (event.key !== "Escape") return;
    if (sponsorModal && !sponsorModal.hidden) {
      event.preventDefault();
      closeSponsor();
      return;
    }
    if (drawerOpen()) {
      event.preventDefault();
      setDrawer(false, true);
      return;
    }
    if (sponsorPromptVisible) {
      event.preventDefault();
      hideSponsorPrompt(true);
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

  // Keep the rendered example and the clipboard in sync.
  var placement = document.querySelector(".placement");
  if (placement) {
    var screenExample = placement.querySelector(".screen");
    var example = document.querySelector("#placement-code code");

    function updatePlacement() {
      var settings = {};
      placement.querySelectorAll("select").forEach(function (field) {
        settings[field.name] = field.value;
      });
      var bar = settings.barPosition;
      var opposite = bar === "top" ? "bottom" : "top";
      screenExample.dataset.bar = bar;
      screenExample.dataset.toast = settings.notifyPosition === "auto" ? opposite : settings.notifyPosition;
      screenExample.dataset.osd = settings.osdPosition === "auto" ? opposite : settings.osdPosition;
      var raw = JSON.stringify(settings, null, 2);
      example.dataset.raw = raw;
      example.innerHTML = colourise(raw, "json");
    }

    placement.hidden = false;
    placement.addEventListener("change", updatePlacement);
    updatePlacement();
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
    var tocLocked = false;
    var tocIgnoreScrollUntil = 0;

    function markToc() {
      ticking = false;
      if (tocLocked || !headings.length) return;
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
      if (tocLocked) {
        if (performance.now() > tocIgnoreScrollUntil) {
          tocLocked = false;
        } else {
          return;
        }
      }
      if (!ticking) {
        ticking = true;
        window.requestAnimationFrame(markToc);
      }
    }

    function unlockToc() {
      if (!tocLocked) return;
      tocLocked = false;
      onScroll();
    }

    tocLinks.forEach(function (link) {
      link.addEventListener("click", function (event) {
        var id = decodeURIComponent(link.getAttribute("href").slice(1));
        var target = document.getElementById(id);
        if (!target) return;

        event.preventDefault();
        tocLocked = true;
        tocIgnoreScrollUntil = performance.now() + 300;

        tocLinks.forEach(function (candidate) {
          candidate.classList.remove("active");
        });
        link.classList.add("active");

        try {
          history.pushState(null, "", "#" + id);
        } catch (err) {
          /* file:// previews can refuse history updates. */
        }

        var top =
          target.getBoundingClientRect().top + window.scrollY - 82;
        if (top < 0) top = 0;
        try {
          window.scrollTo({ top: top, behavior: "instant" });
        } catch (err) {
          window.scrollTo(0, top);
        }

        if (!target.hasAttribute("tabindex")) {
          target.setAttribute("tabindex", "-1");
        }
        try {
          target.focus({ preventScroll: true });
        } catch (err) {
          target.focus();
        }
      });
    });

    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    window.addEventListener("wheel", unlockToc, { passive: true });
    window.addEventListener("touchstart", unlockToc, { passive: true });
    window.addEventListener("keydown", function (event) {
      if (
        ["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", " "].indexOf(
          event.key
        ) >= 0
      ) {
        unlockToc();
      }
    });
    markToc();
  }

  /* --------------------------------------------------- module previews */
  var stage = document.querySelector("[data-stage]");

  if (stage) {
    var rows = Array.prototype.slice.call(document.querySelectorAll("[data-preview]"));
    var cards = Array.prototype.slice.call(stage.querySelectorAll("[data-preview-card]"));
    var workbench = stage.closest ? stage.closest(".workbench") : null;
    var picker = stage.querySelector("[data-preview-picker]");
    var previewSelect = stage.querySelector("[data-preview-select]");
    var previewLink = stage.querySelector("[data-preview-link]");

    stage.querySelectorAll(".mc-seg").forEach(function (group) {
      var choices = group.querySelectorAll("button");
      choices.forEach(function (button) {
        button.addEventListener("click", function () {
          choices.forEach(function (item) {
            item.classList.toggle("on", item === button);
            item.setAttribute("aria-pressed", String(item === button));
          });
        });
      });
    });

    function activatePreview(name) {
      cards.forEach(function (card) {
        card.hidden = card.getAttribute("data-preview-card") !== name;
      });

      var activeRow = null;
      rows.forEach(function (row) {
        var active = row.getAttribute("data-preview") === name;
        row.classList.toggle("is-active", active);
        if (active) activeRow = row;
      });

      if (previewSelect && previewSelect.value !== name) {
        previewSelect.value = name;
      }

      if (previewLink && activeRow) {
        var href = activeRow.getAttribute("href");
        if (href) previewLink.setAttribute("href", href);
        var title = activeRow.getAttribute("data-title") || name;
        previewLink.textContent = "Open " + title;
        previewLink.hidden = false;
      }
    }

    if (workbench && picker && previewSelect) {
      rows.forEach(function (row) {
        var option = document.createElement("option");
        option.value = row.getAttribute("data-preview");
        option.textContent = row.getAttribute("data-title") || option.value;
        previewSelect.appendChild(option);
      });

      picker.hidden = false;
      workbench.classList.add("has-preview-select");
      previewSelect.addEventListener("change", function () {
        activatePreview(previewSelect.value);
      });
    }

    rows.forEach(function (row) {
      function show() {
        activatePreview(row.getAttribute("data-preview"));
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
      activatePreview(first.getAttribute("data-preview"));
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
  /* ---------------------------------------------------------- sponsorship */
  var FUNDING = [
    {
      name: "GitHub Sponsors",
      url: "https://github.com/sponsors/vyrx-dev",
      icon: "github"
    },
    {
      name: "Ko-fi",
      url: "https://ko-fi.com/vyrxx",
      icon: "coffee"
    },
    {
      name: "Buy Me a Coffee",
      url: "https://buymeacoffee.com/vyrx",
      icon: "heart"
    },
    {
      name: "PayPal",
      url: "https://paypal.me/vyrxxx",
      icon: "card"
    }
  ];
  var SPONSOR_DISMISSED_KEY = "obar-sponsor-dismissed";
  var sponsorReducedMotion =
    window.matchMedia &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  var sponsorPromptDismissed = false;
  var sponsorPromptTimer = null;

  try {
    sponsorPromptDismissed =
      localStorage.getItem(SPONSOR_DISMISSED_KEY) === "1";
  } catch (err) {
    sponsorPromptDismissed = false;
  }

  function sponsorDismissed() {
    return sponsorPromptDismissed;
  }

  function persistSponsorDismissal() {
    sponsorPromptDismissed = true;
    try {
      localStorage.setItem(SPONSOR_DISMISSED_KEY, "1");
    } catch (err) {
      /* Private mode: the in-memory flag still stops the prompt. */
    }
    if (sponsorPromptTimer !== null) {
      window.clearInterval(sponsorPromptTimer);
      sponsorPromptTimer = null;
    }
  }

  var headerActions = document.querySelector(".topbar-actions");
  if (headerActions && !headerActions.querySelector("[data-sponsor-open]")) {
    var sponsorButton = document.createElement("button");
    sponsorButton.type = "button";
    sponsorButton.className = "sponsor-btn";
    sponsorButton.setAttribute("data-sponsor-open", "");
    sponsorButton.setAttribute("aria-label", "Sponsor Obar");
    sponsorButton.setAttribute("aria-haspopup", "dialog");
    sponsorButton.setAttribute("aria-controls", "sponsor-dialog");
    sponsorButton.innerHTML =
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#heart"></use></svg>' +
      "<span>Sponsor</span>";

    var themeToggle = headerActions.querySelector("[data-theme-toggle]");
    var insertRef = themeToggle || headerActions.firstChild;

    var xLink = document.createElement("a");
    xLink.className = "icon-btn social-link";
    xLink.href = "https://x.com/amitwt";
    xLink.target = "_blank";
    xLink.rel = "noopener noreferrer";
    xLink.setAttribute("aria-label", "X");
    xLink.setAttribute("title", "X");
    xLink.innerHTML =
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#x"></use></svg>';

    var githubLink = document.createElement("a");
    githubLink.className = "icon-btn social-link";
    githubLink.href = "https://github.com/vyrx-dev/obar";
    githubLink.target = "_blank";
    githubLink.rel = "noopener noreferrer";
    githubLink.setAttribute("aria-label", "GitHub");
    githubLink.setAttribute("title", "GitHub");
    githubLink.innerHTML =
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#github"></use></svg>';

    headerActions.insertBefore(xLink, insertRef);
    headerActions.insertBefore(githubLink, xLink);
    headerActions.insertBefore(sponsorButton, githubLink);
  }

  var sponsorModal = document.createElement("div");
  sponsorModal.className = "sponsor-modal";
  sponsorModal.hidden = true;
  sponsorModal.innerHTML =
    '<div class="sponsor-backdrop" data-sponsor-close></div>' +
    '<div class="sponsor-dialog" id="sponsor-dialog" role="dialog" aria-modal="true" aria-labelledby="sponsor-title">' +
    '<button class="sponsor-close" type="button" data-sponsor-close aria-label="Close sponsor dialog">' +
    '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg></button>' +
    '<p class="sponsor-kicker">Sponsorship</p>' +
    '<h2 id="sponsor-title">Support Obar</h2>' +
    '<p class="sponsor-note">If OBAR earned a place on your desktop, you can support its development.</p>' +
    '<div class="sponsor-list">' +
    FUNDING.map(function (platform) {
      return (
        '<a class="sponsor-platform" href="' +
        platform.url +
        '" target="_blank" rel="noopener noreferrer">' +
        '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#' +
        platform.icon +
        '"></use></svg>' +
        '<span class="sponsor-platform-copy"><strong>' +
        platform.name +
        "</strong></span>" +
        '<svg class="i ext-i" width="12" height="12" aria-hidden="true"><use href="assets/icons.svg#external"></use></svg>' +
        "</a>"
      );
    }).join("") +
    "</div>" +
    "</div>";
  document.body.appendChild(sponsorModal);

  var sponsorPrompt = document.createElement("aside");
  sponsorPrompt.className = "sponsor-prompt";
  sponsorPrompt.hidden = true;
  sponsorPrompt.setAttribute("aria-label", "Support OBAR");
  sponsorPrompt.innerHTML =
    "<h2>Enjoying OBAR?</h2>" +
    "<p>If you find the project useful, consider supporting its development.</p>" +
    '<div class="sponsor-prompt-actions">' +
    '<button class="sponsor-prompt-open" type="button">Sponsor</button>' +
    '<button class="sponsor-prompt-later" type="button">Maybe later</button>' +
    '<button class="sponsor-prompt-dismiss" type="button" aria-label="Dismiss sponsorship prompt">×</button>' +
    "</div>";
  document.body.appendChild(sponsorPrompt);

  var sponsorLastFocus = null;
  var sponsorPromptElapsed = 0;
  var sponsorPromptVisible = false;
  var sponsorPromptHideTimer = null;

  var film = document.querySelector("dialog.film");
  var watch = document.getElementById("watch-film");
  if (watch && film && film.showModal) {
    var video = film.querySelector("video");
    watch.setAttribute("aria-haspopup", "dialog");
    watch.addEventListener("click", function (event) {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      hideSponsorPrompt(false);
      overlayState.modal = true;
      syncScrollLock();
      film.showModal();
      video.src = watch.href;
      video.play().catch(function () {
        // Native controls remain available if playback requires another tap.
      });
    });
    film.addEventListener("click", function (event) {
      if (event.target === film) film.close();
    });
    film.addEventListener("close", function () {
      video.pause();
      video.removeAttribute("src");
      video.load();
      overlayState.modal = false;
      sponsorPromptElapsed = 0;
      syncScrollLock();
    });
  }

  function sponsorFocusables() {
    return Array.prototype.slice.call(
      sponsorModal.querySelectorAll(
        'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'
      )
    );
  }

  function openSponsor() {
    if (!sponsorModal.hidden) return;
    var trigger = document.activeElement;
    if (trigger && trigger.closest && trigger.closest(".sponsor-prompt")) {
      trigger =
        document.querySelector("[data-sponsor-open]") || trigger;
    }
    sponsorLastFocus = trigger;
    sponsorPromptElapsed = 0;
    hideSponsorPrompt(false);
    sponsorModal.hidden = false;
    overlayState.modal = true;
    syncScrollLock();
    syncInertState();
    var close = sponsorModal.querySelector(".sponsor-close");
    (close || sponsorFocusables()[0] || sponsorModal).focus();
    if (sponsorPromptVisible) sponsorPromptVisible = false;
  }

  function closeSponsor() {
    if (sponsorModal.hidden) return;
    sponsorModal.hidden = true;
    overlayState.modal = false;
    syncScrollLock();
    syncInertState();
    sponsorPromptElapsed = 0;

    var focusTarget = sponsorLastFocus;
    if (
      focusTarget &&
      focusTarget.closest &&
      focusTarget.closest("[inert]")
    ) {
      focusTarget = null;
    }
    if (!focusTarget) {
      focusTarget = drawerOpen() ? drawerClose : document.querySelector(".brand");
    }
    if (focusTarget && typeof focusTarget.focus === "function") {
      focusTarget.focus();
    }
    sponsorLastFocus = null;
  }

  function showSponsorPrompt() {
    if (
      sponsorDismissed() ||
      sponsorPromptVisible ||
      !sponsorModal.hidden ||
      overlayState.drawer ||
      overlayState.modal
    ) {
      return;
    }
    window.clearTimeout(sponsorPromptHideTimer);
    sponsorPrompt.hidden = false;
    sponsorPromptVisible = true;
    if (sponsorReducedMotion) {
      sponsorPrompt.classList.add("is-visible");
      return;
    }
    window.requestAnimationFrame(function () {
      sponsorPrompt.classList.add("is-visible");
    });
  }

  function hideSponsorPrompt(persist) {
    if (persist) persistSponsorDismissal();
    var hadFocus = sponsorPrompt.contains(document.activeElement);
    sponsorPrompt.classList.remove("is-visible");
    sponsorPromptVisible = false;
    window.clearTimeout(sponsorPromptHideTimer);
    sponsorPromptHideTimer = window.setTimeout(
      function () {
        if (!sponsorPromptVisible) sponsorPrompt.hidden = true;
      },
      sponsorReducedMotion ? 0 : 220
    );
    if (hadFocus || (persist && document.activeElement === document.body)) {
      var target =
        document.querySelector(".sponsor-btn[data-sponsor-open]") ||
        document.querySelector("[data-sponsor-open]") ||
        document.querySelector(".brand");
      if (target) target.focus();
    }
  }

  document.querySelectorAll("[data-sponsor-open]").forEach(function (button) {
    button.addEventListener("click", openSponsor);
  });

  sponsorModal.addEventListener("click", function (event) {
    if (event.target.closest("[data-sponsor-close]")) {
      closeSponsor();
    }
  });

  sponsorModal.addEventListener("keydown", function (event) {
    if (event.key !== "Tab") return;
    var focusable = sponsorFocusables();
    if (!focusable.length) return;
    var first = focusable[0];
    var last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  });

  sponsorPrompt
    .querySelector(".sponsor-prompt-open")
    .addEventListener("click", function () {
      persistSponsorDismissal();
      hideSponsorPrompt(false);
      openSponsor();
    });

  sponsorPrompt
    .querySelector(".sponsor-prompt-later")
    .addEventListener("click", function () {
      hideSponsorPrompt(true);
    });

  sponsorPrompt
    .querySelector(".sponsor-prompt-dismiss")
    .addEventListener("click", function () {
      hideSponsorPrompt(true);
    });

  if (document.getElementById("supporters") && !sponsorDismissed()) {
    sponsorPromptTimer = window.setInterval(function () {
      if (
        document.hidden ||
        sponsorDismissed() ||
        !sponsorModal.hidden ||
        overlayState.drawer ||
        overlayState.modal
      ) {
        return;
      }
      if (sponsorPromptVisible) return;
      sponsorPromptElapsed += 500;
      if (sponsorPromptElapsed >= 10000) showSponsorPrompt();
    }, 500);
  }

})();
