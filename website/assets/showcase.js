/* OBAR overview showcase.
   Pure DOM interactions: video stage, simulated Niri desktop, interactive bar
   cards, notifications, OSD, guided tour, and the live customization rail.
   No frameworks, no build step, no external requests. */
(function () {
  "use strict";

  function $(selector, root) {
    return (root || document).querySelector(selector);
  }

  function $$(selector, root) {
    return Array.prototype.slice.call((root || document).querySelectorAll(selector));
  }

  function clamp(value, min, max) {
    return Math.max(min, Math.min(max, value));
  }

  var reducedMotion =
    window.matchMedia &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  /* ------------------------------------------------------------- build box */
  $$("[data-copy-command]").forEach(function (button) {
    var box = button.closest(".cmd");
    var code = box && box.querySelector("code");
    if (!code) return;
    var initial = button.textContent;
    var timer = null;

    function flash(text) {
      button.textContent = text;
      window.clearTimeout(timer);
      timer = window.setTimeout(function () {
        button.textContent = initial;
      }, 1300);
    }

    button.addEventListener("click", function () {
      var text = code.textContent;
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(
          function () {
            flash("copied");
          },
          fallback
        );
      } else {
        fallback();
      }

      function fallback() {
        var area = document.createElement("textarea");
        area.value = text;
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
    });
  });

  /* --------------------------------------------------------------- video */
  var videoStage = $("[data-video-stage]");
  var video = $("#demo-video");
  var videoPlaceholder = $("[data-video-placeholder]");
  var videoInput = $("[data-video-input]");
  var videoReset = $("[data-video-reset]");
  var videoName = $("[data-video-name]");
  var videoURL = null;

  function loadVideo(file) {
    if (!video || !file) return;
    if (videoURL) URL.revokeObjectURL(videoURL);
    videoURL = URL.createObjectURL(file);
    video.src = videoURL;
    video.hidden = false;
    if (videoPlaceholder) videoPlaceholder.hidden = true;
    if (videoReset) videoReset.hidden = false;
    if (videoName) videoName.textContent = file.name;
    video.load();
    var played = video.play();
    if (played && played.catch) played.catch(function () {});
  }

  function clearVideo() {
    if (!video) return;
    video.pause();
    video.removeAttribute("src");
    video.load();
    video.hidden = true;
    if (videoURL) {
      URL.revokeObjectURL(videoURL);
      videoURL = null;
    }
    if (videoPlaceholder) videoPlaceholder.hidden = false;
    if (videoReset) videoReset.hidden = true;
    if (videoName) videoName.textContent = "";
  }

  if (videoStage && video) {
    var videoPick = $("[data-video-pick]", videoStage);
    if (videoPick && videoInput) {
      videoPick.addEventListener("click", function () {
        videoInput.click();
      });
    }

    if (videoInput) {
      videoInput.addEventListener("change", function () {
        if (videoInput.files && videoInput.files[0]) loadVideo(videoInput.files[0]);
      });
    }

    if (videoReset) {
      videoReset.addEventListener("click", clearVideo);
    }

    ["dragenter", "dragover"].forEach(function (name) {
      videoStage.addEventListener(name, function (event) {
        event.preventDefault();
        videoStage.classList.add("is-dragover");
      });
    });

    ["dragleave", "dragend"].forEach(function (name) {
      videoStage.addEventListener(name, function (event) {
        if (event.target === videoStage) videoStage.classList.remove("is-dragover");
      });
    });

    videoStage.addEventListener("drop", function (event) {
      event.preventDefault();
      videoStage.classList.remove("is-dragover");
      var file = event.dataTransfer && event.dataTransfer.files && event.dataTransfer.files[0];
      if (file) loadVideo(file);
    });
  }

  /* ------------------------------------------------------------ showcase */
  var frame = $("[data-showcase]");
  if (!frame) return;

  var desktop = $("[data-desktop]", frame);
  var bar = $("[data-bar]", frame);
  var workspaceButtons = $$("[data-ws]", frame);
  var moduleButtons = $$("[data-module]", frame);
  var cards = $$("[data-card]", frame);
  var cursor = $("[data-cursor]", frame);
  var toastStack = $("[data-toast-stack]", frame);
  var osd = $("[data-osd]", frame);
  var winTitle = $("[data-win-title]", frame);
  var winBody = $("[data-win-body]", frame);
  var deskLabel = $("[data-desk-label]", frame);
  var liveRegion = $("[data-live-status]", frame);

  var state = {
    barPos: "bottom",
    opacity: 1,
    radius: 0,
    position: "auto",
    workspace: 2,
    profile: "balanced",
    limit: 80,
    dnd: false,
    ghUnread: 3,
    osdCycle: 0,
    openCard: null,
    openAnchor: null
  };

  var workspaceData = {
    1: {
      title: "editor — notes",
      body:
        '<span class="prompt">~/obar</span> nix develop\n' +
        '<span class="muted"># shell ready · go 1.27 · cgo</span>\n\n' +
        '<span class="prompt">~/obar</span> go build -o obar ./cmd/obar\n' +
        '<span class="muted">building… done in 2.4s</span>'
    },
    2: {
      title: "terminal — obar",
      body:
        '<span class="prompt">~/obar</span> ./obar\n' +
        '<span class="muted">wayland: connected · niri: 0.1.10</span>\n\n' +
        '<span class="prompt">~/obar</span> niri msg workspaces\n' +
        '<span class="muted">1 2 3 4 5</span>'
    },
    3: {
      title: "browser — documentation",
      body:
        '<span class="prompt">~/obar/website</span> python3 -m http.server -d . 8080\n' +
        '<span class="muted">Serving HTTP on 0.0.0.0 port 8080</span>\n\n' +
        '<span class="prompt">GET</span> /modules.html\n' +
        '<span class="muted">200 · 24.1 kB · 3 ms</span>'
    },
    4: {
      title: "media — now playing",
      body:
        '<span class="prompt">player</span> Nils Frahm — Says\n' +
        '<span class="muted">All Melody · 2018 · 4:31</span>\n\n' +
        '<span class="prompt">output</span> PipeWire · 42%\n' +
        '<span class="muted">volume OSD ready</span>'
    },
    5: {
      title: "files — wallpapers",
      body:
        '<span class="prompt">~/Pictures/Wallpapers</span> ls\n' +
        '<span class="muted">mountains.jpg  coast.png  paper.webp</span>\n\n' +
        '<span class="prompt">~/Pictures/Wallpapers</span> obar --wall\n' +
        '<span class="muted">picker opened</span>'
    }
  };

  function announce(text) {
    if (liveRegion) liveRegion.textContent = text;
  }

  /* --------------------------------------------------------- workspaces */
  function setWorkspace(number, silent) {
    state.workspace = number;
    workspaceButtons.forEach(function (button) {
      var value = Number(button.getAttribute("data-ws"));
      button.classList.toggle("is-active", value === number);
      button.classList.toggle("is-unfocused", value === 4 && value !== number);
      button.setAttribute("aria-pressed", value === number ? "true" : "false");
    });

    if (desktop) desktop.setAttribute("data-workspace", String(number));
    if (deskLabel) deskLabel.textContent = "workspace " + number;

    var data = workspaceData[number];
    if (data) {
      if (winTitle) winTitle.textContent = data.title;
      if (winBody) winBody.innerHTML = data.body;
    }

    if (!silent) announce("Workspace " + number);
  }

  workspaceButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      setWorkspace(Number(button.getAttribute("data-ws")));
    });
  });

  if (bar) {
    var wheelLock = 0;
    bar.addEventListener(
      "wheel",
      function (event) {
        var ws = event.target.closest("[data-ws]");
        if (!ws) return;
        event.preventDefault();
        var now = Date.now();
        if (now - wheelLock < 130) return;
        wheelLock = now;
        var direction = event.deltaY > 0 ? 1 : -1;
        var next = clamp(state.workspace + direction, 1, 5);
        setWorkspace(next);
      },
      { passive: false }
    );
  }

  /* ------------------------------------------------------------- cards */
  function hideCards() {
    cards.forEach(function (card) {
      card.hidden = true;
      card.removeAttribute("data-open");
    });
    moduleButtons.forEach(function (button) {
      button.setAttribute("aria-expanded", "false");
    });
    state.openCard = null;
    state.openAnchor = null;
  }

  function positionCard(card, anchor) {
    if (!desktop || !card || !anchor) return;
    var desk = desktop.getBoundingClientRect();
    var rect = anchor.getBoundingClientRect();
    var width = card.offsetWidth;
    var left = rect.left - desk.left + rect.width / 2 - width / 2;
    left = clamp(left, 8, desk.width - width - 8);
    card.style.left = left + "px";
  }

  function openCard(name, anchor) {
    if (state.openCard === name && state.openAnchor === anchor) {
      hideCards();
      return;
    }

    hideCards();
    var card = $('[data-card="' + name + '"]', frame);
    if (!card) return;

    card.hidden = false;
    card.setAttribute("data-open", "true");
    state.openCard = name;
    state.openAnchor = anchor;

    moduleButtons.forEach(function (button) {
      button.setAttribute(
        "aria-expanded",
        button === anchor ? "true" : "false"
      );
    });

    positionCard(card, anchor);

    if (name === "notifications") refreshNotifications();
    if (name === "github") refreshGitHub();
  }

  function closeButton(card) {
    return $("[data-card-close]", card);
  }

  cards.forEach(function (card) {
    var close = closeButton(card);
    if (close) {
      close.addEventListener("click", hideCards);
    }
  });

  if (desktop) {
    desktop.addEventListener("click", function (event) {
      if (
        event.target.closest(".obar-live") ||
        event.target.closest(".live-card") ||
        event.target.closest(".toast") ||
        event.target.closest(".live-osd") ||
        event.target.closest("[data-cursor]")
      ) {
        return;
      }
      hideCards();
    });
  }

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") hideCards();
  });

  window.addEventListener("resize", function () {
    if (state.openCard && state.openAnchor) {
      var card = $('[data-card="' + state.openCard + '"]', frame);
      if (card && !card.hidden) positionCard(card, state.openAnchor);
    }
    updateEdges();
  });

  /* ---------------------------------------------------------- bar modules */
  var genericCopy = {
    media: {
      kicker: "mpris",
      title: "now playing",
      body: "Nils Frahm · Says — left-click toggles playback in the demo. In OBAR, the media card carries cover art, seek and transport."
    },
    tray: {
      kicker: "status notifier",
      title: "tray",
      body: "Three items are hosted here. Left-click opens the item's dbusmenu; middle-click toggles the hover drawer."
    },
    bluetooth: {
      kicker: "bluez",
      title: "bluetooth",
      body: "WH-1000XM5 connected · 72%. The real card pins connected devices as hero boxes and keeps pairing scoped to the open card."
    },
    cpu: {
      kicker: "/proc/stat",
      title: "cpu",
      body: "14% on the shared two-second tick. At 92% or above the value takes the danger red."
    },
    memory: {
      kicker: "/proc/meminfo",
      title: "memory",
      body: "6.1 GiB used, derived from MemTotal minus MemAvailable. No color threshold; it is meant to be read."
    },
    disk: {
      kicker: "root filesystem",
      title: "disk",
      body: "48% used, sampled every thirty seconds on the shared tick."
    },
    ai: {
      kicker: "ai-usagebar",
      title: "ai usage",
      body: "85% of the shortest active window. The glyph tints amber at 75% and red at 92%; the card lists every account."
    }
  };

  function openGeneric(name) {
    var card = $('[data-card="generic"]', frame);
    if (!card) return;
    var copy = genericCopy[name] || {
      kicker: "module",
      title: name,
      body: "A compiled-in OBAR module."
    };
    var kicker = $("[data-generic-kicker]", card);
    var title = $("[data-generic-title]", card);
    var body = $("[data-generic-body]", card);
    if (kicker) kicker.textContent = copy.kicker;
    if (title) title.textContent = copy.title;
    if (body) body.textContent = copy.body;
    if (name === "media") {
      var mediaButton = $('[data-module="media"]', frame);
      openCard("generic", mediaButton);
      togglePlay();
    } else {
      var anchor = $('[data-module="' + name + '"]', frame);
      openCard("generic", anchor);
    }
  }

  function togglePlay() {
    var media = $('[data-module="media"]', frame);
    if (!media) return;
    var playing = media.classList.toggle("playing");
    var title = $("[data-media-title]", media);
    if (title) title.textContent = playing ? "Says" : "Says";
    announce(playing ? "Media playing" : "Media paused");
  }

  moduleButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      var name = button.getAttribute("data-module");
      if (name === "battery" || name === "wifi" || name === "github") {
        openCard(name, button);
      } else if (name === "clock") {
        openCard("notifications", button);
      } else if (name === "volume") {
        showOSD("volume");
      } else {
        openGeneric(name);
      }
    });
  });

  var volumeButton = $('[data-module="volume"]', frame);
  if (volumeButton) {
    volumeButton.addEventListener(
      "wheel",
      function (event) {
        event.preventDefault();
        var value = clamp(62 + (event.deltaY > 0 ? -5 : 5), 0, 100);
        showOSD("volume", value);
      },
      { passive: false }
    );
  }

  /* ------------------------------------------------------------ battery */
  var profileButtons = $$("[data-profile-seg] button", frame);
  var limitButtons = $$("[data-limit-seg] button", frame);

  function setProfile(name) {
    state.profile = name;
    profileButtons.forEach(function (button) {
      var on = button.getAttribute("data-profile") === name;
      button.classList.toggle("on", on);
      button.setAttribute("aria-pressed", on ? "true" : "false");
    });
    var label = $("[data-profile-label]", frame);
    if (label) label.textContent = name;
  }

  function setLimit(percent) {
    state.limit = percent;
    limitButtons.forEach(function (button) {
      var on = Number(button.getAttribute("data-limit")) === percent;
      button.classList.toggle("on", on);
      button.setAttribute("aria-pressed", on ? "true" : "false");
    });
    var label = $("[data-limit-label]", frame);
    if (label) label.textContent = percent >= 100 ? "off" : percent + "%";
    announce("Charge limit set to " + percent + "%");
  }

  profileButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      setProfile(button.getAttribute("data-profile"));
    });
  });

  limitButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      setLimit(Number(button.getAttribute("data-limit")));
    });
  });

  /* --------------------------------------------------------------- wifi */
  var wifiNetworks = $$("[data-wifi-net]", frame);
  wifiNetworks.forEach(function (button) {
    button.addEventListener("click", function () {
      var ssid = button.getAttribute("data-net-ssid");
      var meta = button.getAttribute("data-net-meta");
      var signal = button.getAttribute("data-net-signal");
      var name = $("[data-wifi-ssid]", frame);
      var detail = $("[data-wifi-meta]", frame);
      var strength = $("[data-wifi-signal]", frame);
      if (name) name.textContent = ssid;
      if (detail) detail.textContent = meta;
      if (strength) strength.textContent = signal;
      announce("Connected to " + ssid + " in the demo");
      addNotification("Wi-Fi", "Connected to " + ssid);
      if (!state.dnd) {
        createToast({
          app: "Wi-Fi",
          title: "Connected",
          body: ssid + " · " + meta
        });
      }
    });
  });

  /* ------------------------------------------------------------- github */
  var ghTabs = $$("[data-gh-tab]", frame);
  var ghPanels = $$("[data-gh-panel]", frame);
  var ghItems = $$("[data-gh-item]", frame);

  function selectGhTab(tab) {
    ghTabs.forEach(function (button) {
      var on = button === tab;
      button.setAttribute("aria-selected", on ? "true" : "false");
      button.setAttribute("tabindex", on ? "0" : "-1");
    });
    ghPanels.forEach(function (panel) {
      panel.hidden = panel.getAttribute("data-gh-panel") !== tab.getAttribute("data-gh-tab");
    });
  }

  ghTabs.forEach(function (tab) {
    tab.addEventListener("click", function () {
      selectGhTab(tab);
    });
    tab.addEventListener("keydown", function (event) {
      var index = ghTabs.indexOf(tab);
      var next = null;
      if (event.key === "ArrowRight") next = ghTabs[(index + 1) % ghTabs.length];
      if (event.key === "ArrowLeft") next = ghTabs[(index - 1 + ghTabs.length) % ghTabs.length];
      if (event.key === "Home") next = ghTabs[0];
      if (event.key === "End") next = ghTabs[ghTabs.length - 1];
      if (next) {
        event.preventDefault();
        next.focus();
        selectGhTab(next);
      }
    });
  });

  function unreadCount() {
    return ghItems.filter(function (item) {
      return item.getAttribute("data-unread") === "true";
    }).length;
  }

  function refreshGitHub() {
    var unread = unreadCount();
    state.ghUnread = unread;
    var barBadge = $("[data-gh-badge]", frame);
    if (barBadge) barBadge.textContent = String(unread);
    var count = $("[data-gh-count]", frame);
    if (count) count.textContent = String(unread);
  }

  function markRead(item) {
    if (item.getAttribute("data-unread") !== "true") return;
    item.setAttribute("data-unread", "false");
    item.classList.add("is-read");
    var button = $("[data-gh-mark]", item);
    if (button) button.disabled = true;
    refreshGitHub();
    announce("Thread marked read");
  }

  ghItems.forEach(function (item) {
    var mark = $("[data-gh-mark]", item);
    if (mark) {
      mark.addEventListener("click", function () {
        markRead(item);
      });
    }
  });

  var markAll = $("[data-gh-markall]", frame);
  if (markAll) {
    markAll.addEventListener("click", function () {
      ghItems.forEach(function (item) {
        item.setAttribute("data-unread", "false");
        item.classList.add("is-read");
        var button = $("[data-gh-mark]", item);
        if (button) button.disabled = true;
      });
      refreshGitHub();
      announce("All GitHub threads marked read");
    });
  }

  /* -------------------------------------------------------- notifications */
  var notifList = $("[data-notif-list]", frame);
  var notifCount = $("[data-notif-count]", frame);
  var notifEmpty = $("[data-notif-empty]", frame);
  var dndButton = $("[data-dnd]", frame);

  function notifItems() {
    return $$("[data-notif-item]", frame);
  }

  function refreshNotifications() {
    var items = notifItems();
    if (notifCount) notifCount.textContent = String(items.length);
    if (notifEmpty) notifEmpty.hidden = items.length > 0;
  }

  function addNotification(title, body) {
    if (!notifList) return;
    var item = document.createElement("div");
    item.className = "notif-item";
    item.setAttribute("data-notif-item", "");

    var titleLine = document.createElement("div");
    titleLine.className = "n-title";
    titleLine.textContent = title;

    var bodyLine = document.createElement("div");
    bodyLine.className = "n-body";
    bodyLine.textContent = body;

    var time = document.createElement("div");
    time.className = "n-time";
    time.textContent = "now";

    var close = document.createElement("button");
    close.className = "n-close";
    close.type = "button";
    close.setAttribute("aria-label", "Dismiss notification");
    close.innerHTML =
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg>';
    close.addEventListener("click", function () {
      item.remove();
      refreshNotifications();
    });

    item.appendChild(close);
    item.appendChild(titleLine);
    item.appendChild(bodyLine);
    item.appendChild(time);
    notifList.insertBefore(item, notifList.firstChild);
    refreshNotifications();
  }

  function dismissNotification(item) {
    item.remove();
    refreshNotifications();
    announce("Notification dismissed");
  }

  $$("[data-notif-dismiss]", frame).forEach(function (button) {
    button.addEventListener("click", function () {
      var item = button.closest("[data-notif-item]");
      if (item) dismissNotification(item);
    });
  });

  var clearNotifications = $("[data-notif-clear]", frame);
  if (clearNotifications) {
    clearNotifications.addEventListener("click", function () {
      notifItems().forEach(function (item) {
        item.remove();
      });
      refreshNotifications();
      announce("All notifications cleared");
    });
  }

  function setDnd(on) {
    state.dnd = on;
    if (dndButton) {
      dndButton.classList.toggle("dnd-on", on);
      dndButton.setAttribute("aria-pressed", on ? "true" : "false");
      dndButton.setAttribute(
        "aria-label",
        on ? "Do not disturb is on" : "Do not disturb is off"
      );
      dndButton.setAttribute("title", on ? "Do not disturb: on" : "Do not disturb: off");
    }
    announce(on ? "Do not disturb on" : "Do not disturb off");
  }

  if (dndButton) {
    dndButton.addEventListener("click", function () {
      setDnd(!state.dnd);
    });
  }

  /* --------------------------------------------------------------- toast */
  function edgeForPopup() {
    if (state.position !== "auto") return state.position;
    return state.barPos === "bottom" ? "top" : "bottom";
  }

  function createToast(options) {
    if (!toastStack) return null;
    var toast = document.createElement("div");
    toast.className = "toast" + (options.critical ? " critical" : "");

    var close = document.createElement("button");
    close.className = "t-close";
    close.type = "button";
    close.setAttribute("aria-label", "Dismiss notification");
    close.innerHTML =
      '<svg class="i" aria-hidden="true"><use href="assets/icons.svg#close"></use></svg>';

    var app = document.createElement("div");
    app.className = "t-app";
    app.textContent = options.app || "OBAR";

    var title = document.createElement("div");
    title.className = "t-title";
    title.textContent = options.title || "Notification";

    var body = document.createElement("div");
    body.className = "t-body";
    body.textContent = options.body || "";

    var timer = null;
    function remove() {
      if (!toast.parentNode) return;
      toast.classList.add("leaving");
      window.setTimeout(function () {
        toast.remove();
      }, 170);
    }
    function schedule(ms) {
      window.clearTimeout(timer);
      timer = window.setTimeout(remove, ms);
    }

    close.addEventListener("click", remove);
    toast.addEventListener("mouseenter", function () {
      window.clearTimeout(timer);
    });
    toast.addEventListener("mouseleave", function () {
      schedule(2600);
    });

    toast.appendChild(close);
    toast.appendChild(app);
    toast.appendChild(title);
    toast.appendChild(body);
    toastStack.insertBefore(toast, toastStack.firstChild);
    schedule(7200);
    return toast;
  }

  function sendNotification() {
    var body = "A new notification arrived at " + clockText() + ".";
    addNotification("OBAR", body);
    if (state.dnd) {
      setStatus("DND is on — the notification was kept in the center.");
      announce("Notification kept in the center because Do Not Disturb is on");
      return;
    }
    createToast({ app: "OBAR", title: "Notification", body: body });
    setStatus("Toast sent. It follows the popup edge.");
    announce("Notification sent");
  }

  function clockText() {
    var clock = $("[data-module='clock']", frame);
    return clock ? clock.textContent.trim() : "21:40";
  }

  /* ----------------------------------------------------------------- OSD */
  var osdTimer = null;
  var osdValue = $("[data-osd-value]", frame);
  var osdFill = $("[data-osd-fill]", frame);
  var osdLabel = $("[data-osd-label]", frame);
  var osdIcons = $$("[data-osd-icon]", frame);

  function showOSD(type, value) {
    if (!osd) return;
    var percent = Number(value);
    if (Number.isNaN(percent)) {
      percent = type === "brightness" ? 45 : 62;
    }
    percent = clamp(percent, 0, 100);

    if (osdLabel) osdLabel.textContent = type === "brightness" ? "brightness" : "volume";
    if (osdValue) osdValue.textContent = percent + "%";
    if (osdFill) osdFill.style.width = percent + "%";
    if (type === "volume") {
      var volumeValue = $("[data-volume-value]", frame);
      if (volumeValue) volumeValue.textContent = percent + "%";
      if (volumeButton) volumeButton.setAttribute("aria-label", "Volume " + percent + " percent");
    }
    osdIcons.forEach(function (icon) {
      icon.hidden = icon.getAttribute("data-osd-icon") !== type;
    });

    updateEdges();
    osd.classList.add("show");
    window.clearTimeout(osdTimer);
    osdTimer = window.setTimeout(function () {
      osd.classList.remove("show");
    }, 1600);
    announce(type + " " + percent + "%");
  }

  function cycleOSD() {
    state.osdCycle = (state.osdCycle + 1) % 2;
    if (state.osdCycle === 0) {
      showOSD("volume", 62);
    } else {
      showOSD("brightness", 45);
    }
  }

  /* ---------------------------------------------------------- placement */
  var toastEdge = "";
  var osdEdge = "";

  function updateEdges() {
    var edge = edgeForPopup();
    if (toastEdge !== edge) {
      toastEdge = edge;
      frame.setAttribute("data-toast-edge", edge);
    }
    if (osdEdge !== edge) {
      osdEdge = edge;
      frame.setAttribute("data-osd-edge", edge);
    }

    if (toastStack) {
      toastStack.style.top = "";
      toastStack.style.bottom = "";
      if (edge === "top") {
        toastStack.style.top = state.barPos === "top" ? "calc(var(--bar-h) + 10px)" : "12px";
      } else {
        toastStack.style.bottom =
          state.barPos === "bottom" ? "calc(var(--bar-h) + 10px)" : "12px";
      }
    }

    if (osd) {
      osd.style.top = "";
      osd.style.bottom = "";
      if (edge === "top") {
        osd.style.top = state.barPos === "top" ? "calc(var(--bar-h) + 10px)" : "12px";
      } else {
        osd.style.bottom =
          state.barPos === "bottom" ? "calc(var(--bar-h) + 10px)" : "12px";
      }
    }
  }

  /* --------------------------------------------------------- playground */
  var playground = $("[data-playground]", frame);
  var opacityInput = $("[data-opacity]", frame);
  var opacityOut = $("[data-opacity-out]", frame);
  var jsonCode = $("[data-json]", frame);
  var jsonAlpha = $("[data-json-alpha]", frame);
  var pgStatus = $("[data-pg-status]", frame);

  function setStatus(text) {
    if (pgStatus) pgStatus.textContent = text;
  }

  var copyJSON = $("[data-copy-json]", frame);
  if (copyJSON) {
    var copyJSONLabel = copyJSON.textContent;
    var copyJSONTimer = null;

    copyJSON.addEventListener("click", function () {
      if (!jsonCode) return;
      var text = jsonCode.textContent;

      function flash(label) {
        copyJSON.textContent = label;
        copyJSON.classList.add("copied");
        window.clearTimeout(copyJSONTimer);
        copyJSONTimer = window.setTimeout(function () {
          copyJSON.textContent = copyJSONLabel;
          copyJSON.classList.remove("copied");
          copyJSONTimer = null;
        }, 1300);
      }
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(
          function () {
            flash("copied");
          },
          fallback
        );
      } else {
        fallback();
      }

      function fallback() {
        var area = document.createElement("textarea");
        area.value = text;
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
    });
  }

  function syncSettingButtons(group, value) {
    if (!group) return;
    $$("button[data-value]", group).forEach(function (button) {
      var on = button.getAttribute("data-value") === String(value);
      button.classList.toggle("on", on);
      button.setAttribute("aria-pressed", on ? "true" : "false");
    });
  }

  function updateJSON() {
    if (!jsonCode) return;
    var data = {
      settings: {
        barPosition: state.barPos,
        surfaceOpacity: state.opacity >= 1 ? "opaque" : "dim",
        borderRadius: state.radius,
        notifyPosition: state.position,
        osdPosition: state.position
      }
    };
    jsonCode.textContent = JSON.stringify(data, null, 2);
    if (jsonAlpha) {
      jsonAlpha.textContent = "preview α " + state.opacity.toFixed(2);
    }
  }

  function setBarPos(position) {
    state.barPos = position;
    frame.setAttribute("data-bar-pos", position);
    var group = $('[data-setting="bar-pos"]', frame);
    syncSettingButtons(group, position);
    updateEdges();
    if (state.openCard && state.openAnchor) {
      var card = $('[data-card="' + state.openCard + '"]', frame);
      if (card && !card.hidden) positionCard(card, state.openAnchor);
    }
    updateJSON();
    announce("Bar moved to the " + position);
  }

  function setOpacity(value) {
    state.opacity = clamp(Number(value), 0.35, 1);
    frame.style.setProperty("--bar-alpha", state.opacity.toFixed(2));
    if (opacityOut) opacityOut.textContent = state.opacity.toFixed(2);
    if (opacityInput) opacityInput.value = String(state.opacity);
    updateJSON();
  }

  function setRadius(value) {
    state.radius = Number(value);
    frame.style.setProperty("--card-radius", state.radius + "px");
    frame.style.setProperty("--inner-radius", Math.round(state.radius * 0.75) + "px");
    var group = $('[data-setting="radius"]', frame);
    syncSettingButtons(group, state.radius);
    updateJSON();
    announce("Border radius " + state.radius + " pixels");
  }

  function setPosition(value) {
    state.position = value;
    frame.setAttribute("data-popup-pos", value);
    var group = $('[data-setting="position"]', frame);
    syncSettingButtons(group, value);
    updateEdges();
    updateJSON();
    announce("Popups and OSD: " + value);
  }

  if (playground) {
    var barPosGroup = $('[data-setting="bar-pos"]', frame);
    if (barPosGroup) {
      $$("button[data-value]", barPosGroup).forEach(function (button) {
        button.addEventListener("click", function () {
          setBarPos(button.getAttribute("data-value"));
        });
      });
    }

    if (opacityInput) {
      opacityInput.addEventListener("input", function () {
        setOpacity(opacityInput.value);
      });
    }

    var radiusGroup = $('[data-setting="radius"]', frame);
    if (radiusGroup) {
      $$("button[data-value]", radiusGroup).forEach(function (button) {
        button.addEventListener("click", function () {
          setRadius(button.getAttribute("data-value"));
        });
      });
    }

    var positionGroup = $('[data-setting="position"]', frame);
    if (positionGroup) {
      $$("button[data-value]", positionGroup).forEach(function (button) {
        button.addEventListener("click", function () {
          setPosition(button.getAttribute("data-value"));
        });
      });
    }

    var send = $("[data-send]", frame);
    if (send) send.addEventListener("click", sendNotification);

    var triggerOsd = $("[data-osd-cycle]", frame);
    if (triggerOsd) triggerOsd.addEventListener("click", cycleOSD);
  }

  /* --------------------------------------------------------------- tour */
  var tourDock = $("[data-tour]", frame);
  var tourPlay = $("[data-tour-play]", frame);
  var tourSteps = $$("[data-tour-step]", frame);
  var tourResume = $("[data-tour-resume]", frame);
  var tourProgress = $("[data-tour-progress]", frame);
  var tourIndex = $("[data-tour-index]", frame);
  var tourTitle = $("[data-tour-title]", frame);
  var tourText = $("[data-tour-text]", frame);

  var chapters = [
    {
      title: "Workspaces",
      text: "Five cells, full bar height. Click a number or scroll over the row; the fake window follows the workspace and OBAR stays pixel-aligned.",
      target: '[data-ws="3"]',
      run: function () {
        hideCards();
        setDnd(false);
        setWorkspace(3);
      }
    },
    {
      title: "Battery & charge limit",
      text: "The 260 px card keeps the meter, the profile strip and the charge limit on one surface. Click a segment to change it; no subpage.",
      target: '[data-module="battery"]',
      run: function () {
        openCard("battery", $('[data-module="battery"]', frame));
        setProfile("balanced");
        setLimit(80);
      }
    },
    {
      title: "Wi-Fi & frosted cards",
      text: "The connected network is a frosted hero box with band, IP and signal. Available rows keep their saved tags and one-click selection.",
      target: '[data-module="wifi"]',
      run: function () {
        openCard("wifi", $('[data-module="wifi"]', frame));
        var hero = $("[data-wifi-hero]", frame);
        if (hero) {
          hero.classList.add("module-focus");
          window.setTimeout(function () {
            hero.classList.remove("module-focus");
          }, 1300);
        }
      }
    },
    {
      title: "Notifications & DND",
      text: "Right-click the clock for the center. DND is an amber state on the same bell — no icon shift — and toast popups keep the sharp 0 px corners.",
      target: '[data-module="clock"]',
      run: function () {
        openCard("notifications", $('[data-module="clock"]', frame));
        setDnd(true);
      }
    },
    {
      title: "Slim OSDs",
      text: "Volume and brightness use a 200×54 capsule with a 156×6 track. It appears on the edge opposite the bar, or wherever the position setting points.",
      target: '[data-module="volume"]',
      run: function () {
        hideCards();
        showOSD("volume", 62);
      }
    },
    {
      title: "Live customization",
      text: "Move the bar, drag opacity, round the surfaces, and flip popup placement. The JSON on the right updates with every change.",
      target: '[data-module="battery"]',
      run: function () {
        hideCards();
        setBarPos("bottom");
        setOpacity(0.85);
        setRadius(6);
        setPosition("auto");
        if (playground) {
          playground.classList.add("pulse");
          window.setTimeout(function () {
            playground.classList.remove("pulse");
          }, 2400);
        }
      }
    }
  ];

  var tour = {
    index: 0,
    playing: false,
    elapsed: 0,
    last: 0,
    raf: 0,
    actionDone: false,
    started: false,
    done: false,
    manual: false
  };
  var CHAPTER_MS = 6200;

  function updateTourUI() {
    var chapter = chapters[tour.index];
    if (!chapter) return;
    tourSteps.forEach(function (step, index) {
      var on = index === tour.index;
      step.classList.toggle("active", on);
      step.setAttribute("aria-pressed", on ? "true" : "false");
    });
    if (tourIndex) {
      var number = tour.index + 1;
      tourIndex.textContent = (number < 10 ? "0" : "") + number;
    }
    if (tourTitle) tourTitle.textContent = chapter.title;
    if (tourText) tourText.textContent = chapter.text;
    if (tourPlay) {
      tourPlay.classList.toggle("is-playing", tour.playing);
      tourPlay.setAttribute(
        "aria-label",
        tour.playing ? "Pause tour" : tour.done ? "Replay tour" : "Play tour"
      );
    }
  }

  function focusTarget(selector) {
    var target = $(selector, frame);
    if (!target) return;
    target.classList.add("module-focus");
    window.setTimeout(function () {
      target.classList.remove("module-focus");
    }, 1300);
    moveCursor(target);
  }

  function moveCursor(target) {
    if (!cursor || !desktop || !target) return;
    var desk = desktop.getBoundingClientRect();
    var rect = target.getBoundingClientRect();
    var x = rect.left - desk.left + rect.width / 2 - 6;
    var y = rect.top - desk.top + rect.height / 2 - 4;
    cursor.style.transform = "translate(" + x + "px, " + y + "px)";
    cursor.classList.add("visible");
  }

  function stopRaf() {
    if (tour.raf) {
      cancelAnimationFrame(tour.raf);
      tour.raf = 0;
    }
  }

  function tick(now) {
    if (!tour.playing) return;
    var delta = now - tour.last;
    tour.last = now;
    tour.elapsed += delta;
    var chapter = chapters[tour.index];
    var progress = clamp(tour.elapsed / CHAPTER_MS, 0, 1);
    if (tourProgress) tourProgress.style.width = (progress * 100).toFixed(2) + "%";

    if (!tour.actionDone && tour.elapsed > 720) {
      tour.actionDone = true;
      if (chapter && chapter.run) chapter.run();
    }

    if (tour.elapsed >= CHAPTER_MS) {
      if (tour.index < chapters.length - 1) {
        setChapter(tour.index + 1, false);
        startTour(false);
      } else {
        tour.playing = false;
        tour.done = true;
        stopRaf();
        if (cursor) cursor.classList.remove("pulse", "visible");
        updateTourUI();
        if (tourResume) tourResume.hidden = true;
        announce("Tour complete");
      }
      return;
    }

    tour.raf = requestAnimationFrame(tick);
  }

  function startTour(reset) {
    tour.started = true;
    if (reset) {
      tour.elapsed = 0;
      tour.actionDone = false;
      tour.done = false;
    }
    tour.playing = true;
    tour.manual = false;
    tour.last = performance.now();
    if (tourResume) tourResume.hidden = true;
    if (cursor) cursor.classList.add("visible", "pulse");
    updateTourUI();
    stopRaf();
    tour.raf = requestAnimationFrame(tick);
  }

  function pauseTour(manual) {
    tour.playing = false;
    stopRaf();
    if (cursor) cursor.classList.remove("pulse");
    if (manual) {
      tour.manual = true;
      if (tourResume) tourResume.hidden = false;
    }
    updateTourUI();
  }

  function setChapter(index, play) {
    tour.index = clamp(index, 0, chapters.length - 1);
    tour.elapsed = 0;
    tour.actionDone = false;
    tour.done = false;
    updateTourUI();
    var chapter = chapters[tour.index];
    if (chapter) focusTarget(chapter.target);
    if (tourProgress) tourProgress.style.width = "0%";
    if (play) startTour(false);
  }

  tourSteps.forEach(function (step, index) {
    step.addEventListener("click", function () {
      setChapter(index, true);
    });
  });

  if (tourPlay) {
    tourPlay.addEventListener("click", function () {
      if (tour.playing) {
        pauseTour(false);
        return;
      }
      if (tour.done) {
        setChapter(0, true);
        return;
      }
      if (tour.elapsed === 0) {
        setChapter(tour.index, true);
        return;
      }
      startTour(false);
    });
  }

  if (tourResume) {
    tourResume.addEventListener("click", function () {
      startTour(false);
    });
  }

  function takeover() {
    if (tour.playing) {
      pauseTour(true);
    } else if (!tour.started) {
      tour.manual = true;
    }
  }

  if (desktop) {
    desktop.addEventListener("pointerdown", takeover, true);
    desktop.addEventListener("keydown", takeover, true);
  }
  if (playground) {
    playground.addEventListener("pointerdown", takeover, true);
    playground.addEventListener("keydown", takeover, true);
  }

  /* ------------------------------------------------------------- initial */
  setWorkspace(2, true);
  setProfile("balanced");
  setLimit(80);
  selectGhTab(ghTabs[0]);
  refreshGitHub();
  refreshNotifications();
  updateEdges();
  updateJSON();
  updateTourUI();

  window.setTimeout(function () {
    createToast({
      app: "OBAR",
      title: "Live preview",
      body: "Click any module, or press play to follow the six-chapter tour."
    });
  }, 900);

  if (!reducedMotion && "IntersectionObserver" in window) {
    var observer = new IntersectionObserver(
      function (entries) {
        entries.forEach(function (entry) {
          if (!entry.isIntersecting || tour.started || tour.manual) return;
          tour.started = true;
          observer.disconnect();
          window.setTimeout(function () {
            if (!tour.manual && !tour.playing) {
              setChapter(0, false);
              startTour(false);
            }
          }, 950);
        });
      },
      { threshold: 0.32 }
    );
    observer.observe(frame);
  }
})();
