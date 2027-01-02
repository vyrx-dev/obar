/* Obar documentation: small, dependency-free enhancements.
   Theme switching, mobile drawer, copy buttons, code colouring, instant TOC
   navigation and the intentional support dialog. */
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
  if (saved === "light") {
    root.setAttribute("data-theme", "light");
  } else if (saved === "dark") {
    root.setAttribute("data-theme", "dark");
  }

  function isLightTheme() {
    return root.getAttribute("data-theme") === "light";
  }

  function themeButtons() {
    return document.querySelectorAll("[data-theme-toggle]");
  }

  function syncThemeButtons() {
    var light = isLightTheme();
    themeButtons().forEach(function (button) {
      button.setAttribute("aria-pressed", light ? "true" : "false");
      button.setAttribute("aria-label", light ? "Switch to dark mode" : "Switch to light mode");
      button.setAttribute("title", light ? "Switch to dark mode" : "Switch to light mode");
    });
  }

  themeButtons().forEach(function (button) {
    button.addEventListener("click", function () {
      if (isLightTheme()) {
        root.setAttribute("data-theme", "dark");
        storeTheme("dark");
      } else {
        root.setAttribute("data-theme", "light");
        storeTheme("light");
      }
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

  function drawerFocusables() {
    if (!sidebar) return [];
    return Array.prototype.slice
      .call(sidebar.querySelectorAll('a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'))
      .filter(function (element) {
        return !element.hidden && element.closest("[hidden]") === null;
      });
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

    sidebar.addEventListener("keydown", function (event) {
      if (event.key !== "Tab" || !drawerOpen()) return;
      var focusable = drawerFocusables();
      if (!focusable.length) {
        event.preventDefault();
        return;
      }
      var first = focusable[0];
      var last = focusable[focusable.length - 1];
      var active = document.activeElement;

      if (!sidebar.contains(active)) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
        return;
      }
      if (event.shiftKey && active === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        first.focus();
      }
    });
  }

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
        ["\\b(?:if|then|else|elif|fi|for|in|do|done|case|esac|while|until|function|export|local|source|return|set|echo|cd|sudo|nix|go|git|systemctl|mkdir|cp|mv|rm|chmod|chown|curl|wget|env|pkill|pgrep|mktemp|ddcutil|awk|xargs|tr|grep|head|cat|ls|test|tar)\\b", "k"],
        ["(?:^|[ \\t])--?[A-Za-z][A-Za-z0-9-]*", "o"],
        ["\\b(?:true|false)\\b", "n"],
        ["\\b\\d+(?:\\.\\d+)?\\b", "n"]
      ]
    },
    toml: {
      master: new RegExp("(" + HASH_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["^[ \\t]*\\[[^\\]\\n]+\\]", "k"],
        ["^[ \\t]*[A-Za-z_][A-Za-z0-9_.-]*(?=[ \\t]*=)", "k"],
        ["\\b(?:true|false)\\b", "n"],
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
    lua: {
      master: new RegExp("(--\\[\\[[\\s\\S]*?\\]\\]|--[^\\n]*)|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["\\b(?:and|break|do|else|elseif|end|false|for|function|goto|if|in|local|nil|not|or|repeat|return|then|true|until|while)\\b", "k"],
        ["\\b[A-Za-z_][A-Za-z0-9_]*(?=\\s*\\()", "f"],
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
    nix: {
      master: new RegExp("(" + HASH_COMMENT + ")|(" + STRINGS + ")", "gm"),
      json: false,
      inline: [
        ["\\b(?:inherit|with|let|in|rec|if|then|else|true|false|null)\\b", "k"],
        ["\\b[A-Za-z_][A-Za-z0-9_-]*(?=[ \\t]*=)", "attr"],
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
        trimmed.indexOf("/*") === 0 ||
        trimmed.indexOf("--") === 0;

      if (isComment) {
        out += span("c", token);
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
        var copied = false;
        try {
          copied = document.execCommand("copy") === true;
        } catch (err) {
          copied = false;
        }
        document.body.removeChild(area);
        button.focus();
        flash(copied ? "copied" : "select");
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

  function headerOffset() {
    var topbar = document.querySelector(".topbar");
    var height = topbar ? topbar.getBoundingClientRect().height : 64;
    return (height || 64) + 18;
  }

  function focusScrollTarget(id) {
    var target = document.getElementById(id);
    if (!target) return false;
    var top = target.getBoundingClientRect().top + window.scrollY - headerOffset();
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
    return true;
  }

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

    function setCurrentToc(link) {
      tocLinks.forEach(function (candidate) {
        candidate.classList.remove("active");
        candidate.removeAttribute("aria-current");
      });
      if (link) {
        link.classList.add("active");
        link.setAttribute("aria-current", "location");
      }
    }

    function markToc() {
      ticking = false;
      if (tocLocked || !headings.length) return;
      var line = window.scrollY + headerOffset() + 2;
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

      setCurrentToc(headingById[current.id]);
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
        if (!document.getElementById(id)) return;

        event.preventDefault();
        tocLocked = true;
        tocIgnoreScrollUntil = performance.now() + 300;
        setCurrentToc(link);

        try {
          history.pushState(null, "", "#" + id);
        } catch (err) {
          /* file:// previews can refuse history updates. */
        }

        focusScrollTarget(id);
      });
    });

    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    window.addEventListener("hashchange", function () {
      tocLocked = false;
      onScroll();
    });
    window.addEventListener("popstate", function () {
      tocLocked = false;
      onScroll();
    });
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

  /* ---------------------------------------------------------- sponsorship */
  var FUNDING = [
    {
      name: "GitHub Sponsors",
      url: "https://github.com/sponsors/vyrx-dev"
    },
    {
      name: "Ko-fi",
      url: "https://ko-fi.com/vyrxx"
    },
    {
      name: "Buy Me a Coffee",
      url: "https://buymeacoffee.com/vyrx"
    },
    {
      name: "PayPal",
      url: "https://paypal.me/vyrxxx"
    }
  ];

  var EXTERNAL_ICON =
    '<svg class="i ext-i" width="12" height="12" aria-hidden="true">' +
    '<use href="assets/icons.svg#external"></use></svg>';

  function externalAnchor(url, label) {
    return (
      '<a href="' +
      url +
      '" target="_blank" rel="noopener noreferrer">' +
      label +
      EXTERNAL_ICON +
      "</a>"
    );
  }

  var narrowSponsorQuery = window.matchMedia("(max-width: 380px)");

  function syncSponsorLabel(button) {
    if (!button) return;
    if (narrowSponsorQuery.matches) {
      button.setAttribute("aria-label", "Support obar");
    } else {
      button.removeAttribute("aria-label");
    }
  }

  var headerActions = document.querySelector(".topbar-actions");
  if (headerActions && !headerActions.querySelector("[data-sponsor-open]")) {
    var sponsorButton = document.createElement("button");
    sponsorButton.type = "button";
    sponsorButton.className = "sponsor-btn";
    sponsorButton.setAttribute("data-sponsor-open", "");
    sponsorButton.setAttribute("title", "Support obar");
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

    syncSponsorLabel(sponsorButton);
    if (narrowSponsorQuery.addEventListener) {
      narrowSponsorQuery.addEventListener("change", function () {
        syncSponsorLabel(sponsorButton);
      });
    } else if (narrowSponsorQuery.addListener) {
      narrowSponsorQuery.addListener(function () {
        syncSponsorLabel(sponsorButton);
      });
    }
  }

  var koFi = FUNDING.filter(function (platform) {
    return platform.url === "https://ko-fi.com/vyrxx";
  })[0];
  var otherFunding = FUNDING.filter(function (platform) {
    return platform !== koFi;
  });

  var sponsorModal = document.createElement("div");
  sponsorModal.className = "sponsor-modal";
  sponsorModal.hidden = true;
  sponsorModal.innerHTML =
    '<div class="sponsor-backdrop" data-sponsor-close></div>' +
    '<section class="sponsor-dialog" id="sponsor-dialog" role="dialog" aria-modal="true" aria-labelledby="sponsor-title">' +
    '<button class="sponsor-close" type="button" data-sponsor-close aria-label="Close support dialog">' +
    '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg></button>' +
    '<h2 id="sponsor-title" tabindex="-1">There are many ways to support obar.</h2>' +
    "<p>Sharing an idea, reporting a bug, sending a performance report, contributing a fix, or making the wiki a little easier for someone new to understand all make a difference.</p>" +
    "<p>You don't have to be a developer to contribute. Sometimes, simply pointing out something confusing is just as helpful.</p>" +
    '<ul class="support-actions">' +
    "<li>" +
    '<a href="https://github.com/vyrx-dev/obar/issues" target="_blank" rel="noopener noreferrer">Report a bug' +
    EXTERNAL_ICON +
    "</a>" +
    "</li>" +
    "<li>" +
    '<a href="contributing.html#documentation">Improve the wiki and docs</a>' +
    "</li>" +
    "</ul>" +
    '<div class="support-coffee">' +
    "<p>And if you really enjoy using obar and would like to support my work financially, you can always buy me a coffee. It's entirely optional, and I'm just as happy knowing that someone finds the project useful. :)</p>" +
    '<a class="coffee-link" href="' +
    koFi.url +
    '" target="_blank" rel="noopener noreferrer">Buy me a coffee on Ko-fi' +
    EXTERNAL_ICON +
    "</a>" +
    '<ul class="support-alternatives">' +
    otherFunding
      .map(function (platform) {
        return "<li>" + externalAnchor(platform.url, platform.name) + "</li>";
      })
      .join("") +
    "</ul>" +
    "</div>" +
    "</section>";
  document.body.appendChild(sponsorModal);

  var sponsorLastFocus = null;

  function sponsorFocusables() {
    return Array.prototype.slice
      .call(
        sponsorModal.querySelectorAll(
          'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )
      )
      .filter(function (element) {
        return !element.hidden && element.closest("[hidden]") === null;
      });
  }

  function openSponsor(event) {
    if (!sponsorModal.hidden) return;
    var invoker =
      event && event.currentTarget && typeof event.currentTarget.focus === "function"
        ? event.currentTarget
        : document.activeElement;

    if (drawerOpen()) setDrawer(false, false);
    sponsorLastFocus = invoker;

    sponsorModal.hidden = false;
    overlayState.modal = true;
    var dialog = sponsorModal.querySelector(".sponsor-dialog");
    if (dialog) dialog.scrollTop = 0;
    syncScrollLock();
    syncInertState();

    var title = sponsorModal.querySelector("#sponsor-title");
    if (title) {
      try {
        title.focus({ preventScroll: true });
      } catch (err) {
        title.focus();
      }
    }
  }

  function closeSponsor() {
    if (sponsorModal.hidden) return;
    sponsorModal.hidden = true;
    overlayState.modal = false;
    syncScrollLock();
    syncInertState();

    var focusTarget = sponsorLastFocus;
    if (
      !focusTarget ||
      !focusTarget.isConnected ||
      typeof focusTarget.focus !== "function" ||
      (focusTarget.closest && focusTarget.closest("[inert]"))
    ) {
      focusTarget =
        document.querySelector(".sponsor-btn[data-sponsor-open]") ||
        document.querySelector("[data-sponsor-open]") ||
        document.querySelector(".brand");
    }
    if (focusTarget && typeof focusTarget.focus === "function") {
      focusTarget.focus();
    }
    sponsorLastFocus = null;
  }

  document.querySelectorAll("[data-sponsor-open]").forEach(function (button) {
    button.addEventListener("click", openSponsor);
  });

  sponsorModal.addEventListener("click", function (event) {
    if (event.target.closest("[data-sponsor-close]")) {
      closeSponsor();
      return;
    }
    var link = event.target.closest("a[href]");
    if (!link || !sponsorModal.contains(link)) return;
    if (
      link.target === "_blank" ||
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    ) {
      return;
    }
    var url;
    try {
      url = new URL(link.href, window.location.href);
    } catch (err) {
      return;
    }
    if (url.origin !== window.location.origin || url.pathname !== window.location.pathname) {
      return;
    }
    event.preventDefault();
    closeSponsor();
    if (!url.hash) return;
    var id = decodeURIComponent(url.hash.slice(1));
    try {
      history.pushState(null, "", "#" + id);
    } catch (err) {
      try {
        window.location.hash = id;
      } catch (hashErr) {
        /* file:// previews can refuse hash updates. */
      }
    }
    focusScrollTarget(id);
  });

  sponsorModal.addEventListener("keydown", function (event) {
    if (event.key !== "Tab") return;
    var focusable = sponsorFocusables();
    if (!focusable.length) {
      event.preventDefault();
      return;
    }
    var first = focusable[0];
    var last = focusable[focusable.length - 1];
    var active = document.activeElement;
    var title = sponsorModal.querySelector("#sponsor-title");

    if (active === title || !sponsorModal.contains(active)) {
      event.preventDefault();
      (event.shiftKey ? last : first).focus();
      return;
    }
    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  });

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
    }
  });
})();
