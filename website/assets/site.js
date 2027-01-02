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
  var overlayState = { drawer: false, modal: false, lightbox: false };

  function syncScrollLock() {
    var locked = overlayState.drawer || overlayState.modal || overlayState.lightbox;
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
    var modal = overlayState.modal || overlayState.lightbox;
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

  function bindCopyButton(button, getText) {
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
      var text = getText();
      function fallback() {
        var area = document.createElement("textarea");
        area.value = text;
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
        navigator.clipboard.writeText(text).then(function () {
          flash("copied");
        }, fallback);
      } else {
        fallback();
      }
    });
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
    bindCopyButton(button, function () {
      return code.dataset.raw;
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
  var SUPPORT_LINKS = [
    {
      name: "Ko-fi",
      icon: "kofi",
      url: "https://ko-fi.com/vyrxx"
    },
    {
      name: "Buy Me a Coffee",
      icon: "coffee",
      url: "https://buymeacoffee.com/vyrx"
    },
    {
      name: "GitHub Sponsors",
      icon: "github",
      url: "https://github.com/sponsors/vyrx-dev"
    },
    {
      name: "PayPal",
      icon: "paypal",
      url: "https://paypal.me/vyrxxx"
    }
  ];
  var UPI_ID = "theamit.969-4@oksbi";

  var EXTERNAL_ICON =
    '<svg class="i ext-i" width="12" height="12" aria-hidden="true">' +
    '<use href="assets/icons.svg#external"></use></svg>';

  function supportOption(platform) {
    return (
      '<li><a class="support-link" href="' +
      platform.url +
      '" target="_blank" rel="noopener noreferrer">' +
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#' +
      platform.icon +
      '"></use></svg>' +
      "<span>" +
      platform.name +
      "</span>" +
      EXTERNAL_ICON +
      "</a></li>"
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

  var sponsorModal = document.createElement("div");
  sponsorModal.className = "sponsor-modal";
  sponsorModal.hidden = true;
  sponsorModal.innerHTML =
    '<div class="sponsor-backdrop" data-sponsor-close></div>' +
    '<section class="sponsor-dialog" id="sponsor-dialog" role="dialog" aria-modal="true" aria-labelledby="sponsor-title">' +
    '<button class="sponsor-close" type="button" data-sponsor-close aria-label="Close support dialog">' +
    '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg></button>' +
    '<h2 id="sponsor-title" tabindex="-1">Support obar</h2>' +
    "<p>Thanks for considering supporting me. It's completely optional, and I genuinely appreciate it.</p>" +
    '<ul class="support-links">' +
    SUPPORT_LINKS.map(supportOption).join("") +
    "</ul>" +
    '<div class="support-upi">' +
    '<div class="support-upi-info">' +
    '<span class="support-upi-title"><svg class="i" aria-hidden="true"><use href="assets/icons.svg#upi"></use></svg><span>UPI (India)</span></span>' +
    '<div class="support-upi-id"><code>' +
    UPI_ID +
    '</code><button class="support-upi-copy" type="button" data-upi-copy>' +
    '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#copy"></use></svg><span data-copy-label>copy</span></button></div>' +
    "</div>" +
    '<img class="support-upi-qr" src="assets/upi-qr.svg" width="88" height="88" alt="UPI QR code for ' +
    UPI_ID +
    '">' +
    "</div>" +
    "</section>";
  document.body.appendChild(sponsorModal);

  var upiCopyBtn = sponsorModal.querySelector("[data-upi-copy]");
  if (upiCopyBtn) {
    bindCopyButton(upiCopyBtn, function () {
      return UPI_ID;
    });
  }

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

  /* ------------------------------------------------------------ lightbox */
  var lightboxTriggers = document.querySelectorAll("[data-lightbox-src]");
  var lightbox = null;
  var lightboxLastFocus = null;

  function lightboxFocusables() {
    if (!lightbox) return [];
    return Array.prototype.slice
      .call(
        lightbox.querySelectorAll(
          'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )
      )
      .filter(function (element) {
        return !element.hidden && element.closest("[hidden]") === null;
      });
  }

  function setLightboxZoom(zoomed) {
    if (!lightbox) return;
    var stage = lightbox.querySelector(".lightbox-stage");
    var zoomBtn = lightbox.querySelector("[data-lightbox-zoom]");
    if (stage) {
      stage.classList.toggle("is-zoomed", zoomed);
      stage.scrollTop = 0;
      stage.scrollLeft = 0;
    }
    if (zoomBtn) {
      zoomBtn.setAttribute("aria-pressed", zoomed ? "true" : "false");
      zoomBtn.textContent = zoomed ? "Fit" : "100%";
    }
  }

  function closeLightbox() {
    if (!lightbox || lightbox.hidden) return;
    lightbox.hidden = true;
    overlayState.lightbox = false;
    setLightboxZoom(false);
    syncScrollLock();
    syncInertState();

    var target = lightboxLastFocus;
    if (
      target &&
      target.isConnected &&
      typeof target.focus === "function" &&
      !(target.closest && target.closest("[inert]"))
    ) {
      target.focus();
    }
    lightboxLastFocus = null;
  }

  function ensureLightbox() {
    if (lightbox) return lightbox;
    lightbox = document.createElement("div");
    lightbox.className = "lightbox";
    lightbox.hidden = true;
    lightbox.innerHTML =
      '<div class="lightbox-backdrop" data-lightbox-close></div>' +
      '<section class="lightbox-dialog" role="dialog" aria-modal="true" aria-labelledby="lightbox-title">' +
      '<div class="lightbox-bar">' +
      '<h2 class="lightbox-title" id="lightbox-title" tabindex="-1"></h2>' +
      '<div class="lightbox-controls">' +
      '<button class="lightbox-btn" type="button" data-lightbox-zoom aria-pressed="false">100%</button>' +
      '<a class="lightbox-btn" data-lightbox-raw target="_blank" rel="noopener noreferrer">Open image' +
      EXTERNAL_ICON +
      "</a>" +
      '<button class="lightbox-btn lightbox-btn--icon" type="button" data-lightbox-close aria-label="Close diagram preview">' +
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg></button>' +
      "</div>" +
      "</div>" +
      '<div class="lightbox-stage">' +
      '<img class="lightbox-img" src="" alt="" decoding="async">' +
      "</div>" +
      "</section>";
    document.body.appendChild(lightbox);

    lightbox.addEventListener("click", function (event) {
      if (event.target.closest("[data-lightbox-close]")) {
        closeLightbox();
        return;
      }
      if (event.target.closest("[data-lightbox-zoom]") || event.target.classList.contains("lightbox-img")) {
        var stage = lightbox.querySelector(".lightbox-stage");
        setLightboxZoom(!(stage && stage.classList.contains("is-zoomed")));
      }
    });

    lightbox.addEventListener("keydown", function (event) {
      if (event.key !== "Tab") return;
      var focusable = lightboxFocusables();
      if (!focusable.length) {
        event.preventDefault();
        return;
      }
      var first = focusable[0];
      var last = focusable[focusable.length - 1];
      var active = document.activeElement;
      var title = lightbox.querySelector("#lightbox-title");

      if (active === title || !lightbox.contains(active)) {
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

    return lightbox;
  }

  function openLightbox(trigger) {
    if (!trigger) return;
    var src = trigger.getAttribute("data-lightbox-src");
    if (!src) return;
    var box = ensureLightbox();
    if (drawerOpen()) setDrawer(false, false);
    if (sponsorModal && !sponsorModal.hidden) closeSponsor();

    lightboxLastFocus = trigger;
    var titleEl = box.querySelector("#lightbox-title");
    var imgEl = box.querySelector(".lightbox-img");
    var rawEl = box.querySelector("[data-lightbox-raw]");
    var title = trigger.getAttribute("data-lightbox-title") || "Architecture diagram";
    var alt = trigger.getAttribute("data-lightbox-alt") || title;

    if (titleEl) titleEl.textContent = title;
    if (imgEl) {
      imgEl.src = src;
      imgEl.alt = alt;
    }
    if (rawEl) rawEl.href = src;

    setLightboxZoom(false);
    box.hidden = false;
    overlayState.lightbox = true;
    syncScrollLock();
    syncInertState();

    if (titleEl) {
      try {
        titleEl.focus({ preventScroll: true });
      } catch (err) {
        titleEl.focus();
      }
    }
  }

  lightboxTriggers.forEach(function (trigger) {
    trigger.addEventListener("click", function () {
      openLightbox(trigger);
    });
  });

  window.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") return;
    if (lightbox && !lightbox.hidden) {
      event.preventDefault();
      closeLightbox();
      return;
    }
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
