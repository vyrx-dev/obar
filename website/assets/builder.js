(function () {
  "use strict";

  var MODULE_IDS = [
    "workspaces", "media", "recording", "tray", "updates",
    "cpu", "memory", "disk", "ai", "github",
    "bluetooth", "wifi", "volume", "battery", "clock"
  ];
  var TEXT_MODULE_IDS = [
    "cpu", "memory", "disk", "ai", "github",
    "wifi", "volume", "battery", "bluetooth", "updates"
  ];
  var SECTIONS = ["left", "center", "right"];
  var MAX_DISK_PATHS = 6;
  var SVG_NS = "http://www.w3.org/2000/svg";

  var PREVIEW_MODULES = {
    cpu: { icon: "cpu", value: "42%", text: "cpu" },
    memory: { icon: "memory", value: "6.2gb", text: "mem" },
    disk: { icon: "disk", value: "48%", text: "disk" },
    ai: { icon: "spark", value: "31%", text: "ai" },
    github: { icon: "github", value: "2", text: "gh" },
    wifi: { icon: "wifi", value: "", text: "wifi" },
    volume: { icon: "volume", value: "", text: "vol" },
    battery: { icon: "battery", value: "", text: "bat" },
    bluetooth: { icon: "bluetooth", value: "", text: "bt" },
    updates: { icon: "nix", value: "3d", text: "update" }
  };

  var preview = document.getElementById("preview");
  var previewSections = {
    left: document.getElementById("preview-left"),
    center: document.getElementById("preview-center"),
    right: document.getElementById("preview-right")
  };
  var codeEl = document.getElementById("layout-json");
  var statusEl = document.getElementById("builder-status");
  var modulesList = document.getElementById("modules-list");
  var dialogEl = document.getElementById("builder-dialog");
  var openButton = document.getElementById("open-builder");
  var closeButton = document.getElementById("close-builder");

  var defaultLayout = clone(JSON.parse(codeEl.textContent));
  defaultLayout.modules = normalizeModules(defaultLayout.modules);
  var state = clone(defaultLayout);
  var currentJson = "";
  var copyTimer = null;
  var statusTimer = null;
  var draggingId = null;
  var pickedId = null;

  function clone(value) {
    return JSON.parse(JSON.stringify(value));
  }

  function setStatus(text) {
    window.clearTimeout(statusTimer);
    if (!statusEl) return;
    statusEl.textContent = text;
    if (text) {
      statusTimer = window.setTimeout(function () {
        if (statusEl.textContent === text) statusEl.textContent = "";
      }, 3600);
    }
  }

  function validModule(id) {
    return MODULE_IDS.indexOf(id) !== -1;
  }

  function validSection(section) {
    return SECTIONS.indexOf(section) !== -1;
  }

  function defaultSection(id) {
    if (id === "workspaces") return "left";
    if (id === "media") return "center";
    return "right";
  }

  function sectionIndex(section) {
    if (section === "left") return 0;
    if (section === "center") return 1;
    return 2;
  }

  function migrateModuleId(id) {
    return id === "nix" ? "updates" : id;
  }

  function normalizeModules(input) {
    if (!Array.isArray(input)) input = [];
    var seen = Object.create(null);
    var kept = [];
    var maxOrder = { left: 0, center: 0, right: 0 };

    input.forEach(function (raw) {
      if (!raw || typeof raw !== "object") return;
      var id = migrateModuleId(typeof raw.id === "string" ? raw.id : "");
      if (!validModule(id) || seen[id]) return;
      seen[id] = true;
      var section = validSection(raw.section) ? raw.section : defaultSection(id);
      var order = typeof raw.order === "number" && isFinite(raw.order) ? Math.trunc(raw.order) : 0;
      var enabled = typeof raw.enabled === "boolean" ? raw.enabled : true;
      kept.push({ id: id, enabled: enabled, section: section, order: order });
      if (order > maxOrder[section]) maxOrder[section] = order;
    });

    MODULE_IDS.forEach(function (id) {
      if (seen[id]) return;
      var section = defaultSection(id);
      maxOrder[section] += 1;
      kept.push({ id: id, enabled: true, section: section, order: maxOrder[section] });
    });

    kept.sort(function (a, b) {
      if (a.section !== b.section) return sectionIndex(a.section) - sectionIndex(b.section);
      return a.order - b.order;
    });

    var lastSection = null;
    var order = 0;
    kept.forEach(function (item) {
      if (item.section !== lastSection) {
        lastSection = item.section;
        order = 0;
      }
      item.order = order;
      order += 1;
    });
    return kept;
  }

  function canonicalTextModules(input) {
    var seen = Object.create(null);
    if (Array.isArray(input)) {
      input.forEach(function (raw) {
        if (typeof raw !== "string") return;
        var id = migrateModuleId(raw);
        if (TEXT_MODULE_IDS.indexOf(id) !== -1) seen[id] = true;
      });
    }
    return TEXT_MODULE_IDS.filter(function (id) {
      return seen[id];
    });
  }

  function canonicalDiskPaths(input) {
    if (!Array.isArray(input)) input = [];
    var seen = Object.create(null);
    var list = [];
    for (var i = 0; i < input.length; i++) {
      if (typeof input[i] !== "string") continue;
      var path = input[i].trim();
      if (!path || seen[path]) continue;
      seen[path] = true;
      list.push(path);
      if (list.length === MAX_DISK_PATHS) break;
    }
    return list;
  }

  function canonicalBorderRadius(value) {
    var number = typeof value === "number" ? value : Number(value);
    if (!isFinite(number) || number < 0 || Math.floor(number) !== number) return 0;
    if (number > 16) number = 16;
    return number;
  }

  function pick(value, allowed, fallback) {
    return allowed.indexOf(value) !== -1 ? value : fallback;
  }

  function buildLayout() {
    var s = state.settings || {};
    var modules = normalizeModules(state.modules).map(function (item) {
      return {
        id: item.id,
        enabled: item.enabled,
        section: item.section,
        order: item.order
      };
    });
    return {
      version: 1,
      modules: modules,
      settings: {
        barPosition: pick(s.barPosition, ["bottom", "top"], "bottom"),
        borderRadius: canonicalBorderRadius(s.borderRadius),
        diskPaths: canonicalDiskPaths(s.diskPaths),
        mediaCompact: !!s.mediaCompact,
        mediaPlayer: typeof s.mediaPlayer === "string" ? s.mediaPlayer : "",
        notifyPosition: pick(s.notifyPosition, ["auto", "top", "bottom"], "auto"),
        osdPosition: pick(s.osdPosition, ["auto", "top", "bottom"], "auto"),
        surfaceOpacity: pick(s.surfaceOpacity, ["opaque", "dim"], "opaque"),
        textModules: canonicalTextModules(s.textModules),
        timerProgress: typeof s.timerProgress === "boolean" ? s.timerProgress : true,
        trayMode: pick(s.trayMode, ["normal", "drawer"], "normal"),
        workspaceStyle: pick(s.workspaceStyle, ["numbers", "pills"], "numbers")
      }
    };
  }

  function svgIcon(name) {
    var svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("class", "i");
    svg.setAttribute("aria-hidden", "true");
    var use = document.createElementNS(SVG_NS, "use");
    use.setAttribute("href", "assets/icons.svg#" + name);
    svg.appendChild(use);
    return svg;
  }

  function buildPreviewModule(id, settings) {
    var mod = document.createElement("span");
    mod.className = "b-mod";
    mod.dataset.module = id;

    if (id === "workspaces") {
      var ws = document.createElement("span");
      var pills = settings.workspaceStyle === "pills";
      ws.className = "b-ws " + (pills ? "b-ws-pills" : "b-ws-numbers");
      if (pills) {
        for (var i = 0; i < 3; i++) {
          var pill = document.createElement("span");
          pill.className = "b-ws-pill" + (i === 0 ? " is-active" : "");
          ws.appendChild(pill);
        }
      } else {
        ["1", "2", "3"].forEach(function (label, index) {
          var num = document.createElement("span");
          num.className = "b-ws-num" + (index === 0 ? " is-active" : "");
          num.textContent = label;
          ws.appendChild(num);
        });
      }
      mod.appendChild(ws);
      return mod;
    }

    if (id === "media") {
      mod.appendChild(svgIcon("headphones"));
      if (!settings.mediaCompact) {
        var title = document.createElement("span");
        title.className = "b-media-title";
        title.textContent = "Says";
        mod.appendChild(title);
      }
      return mod;
    }

    if (id === "recording") {
      var dot = document.createElement("span");
      dot.className = "b-recording";
      mod.appendChild(dot);
      return mod;
    }

    if (id === "tray") {
      mod.appendChild(svgIcon("tray"));
      return mod;
    }

    if (id === "clock") {
      mod.className += " b-clock";
      mod.textContent = "10:24";
      return mod;
    }

    var meta = PREVIEW_MODULES[id];
    if (!meta) {
      mod.textContent = id;
      return mod;
    }

    if (settings.textModules.indexOf(id) !== -1) {
      mod.className += " b-mod-text";
      mod.textContent = meta.text;
    } else {
      mod.appendChild(svgIcon(meta.icon));
      if (meta.value) {
        var value = document.createElement("span");
        value.className = "b-mod-value";
        value.textContent = meta.value;
        mod.appendChild(value);
      }
    }
    return mod;
  }

  function resolveOverlay(position, barPosition) {
    if (position === "top" || position === "bottom") return position;
    return barPosition === "top" ? "bottom" : "top";
  }

  function renderPreview(layout) {
    var s = layout.settings;
    preview.dataset.bar = s.barPosition;
    preview.dataset.opacity = s.surfaceOpacity;
    preview.style.setProperty("--bp-radius", s.borderRadius + "px");

    var notifyEdge = resolveOverlay(s.notifyPosition, s.barPosition);
    var osdEdge = resolveOverlay(s.osdPosition, s.barPosition);
    preview.dataset.notifyEdge = notifyEdge;
    preview.dataset.notifySame = notifyEdge === s.barPosition ? "true" : "false";
    preview.dataset.osdEdge = osdEdge;
    preview.dataset.osdSame = osdEdge === s.barPosition ? "true" : "false";

    var autoEdge = s.barPosition === "top" ? "bottom" : "top";
    ["notifyPosition", "osdPosition"].forEach(function (key) {
      document.getElementById("set-" + key).options[0].textContent = "Auto (" + autoEdge + ")";
    });

    previewSections.left.textContent = "";
    previewSections.center.textContent = "";
    previewSections.right.textContent = "";
    layout.modules.forEach(function (item) {
      if (!item.enabled) return;
      previewSections[item.section].appendChild(buildPreviewModule(item.id, s));
    });
  }

  function refresh() {
    var layout = buildLayout();
    currentJson = JSON.stringify(layout, null, 2);
    codeEl.textContent = currentJson;
    renderPreview(layout);
  }

  function setSwitchState(id, text) {
    var el = document.getElementById(id);
    if (el) el.textContent = text;
  }

  function syncStaticControls() {
    var s = state.settings || {};
    var barPosition = pick(s.barPosition, ["bottom", "top"], "bottom");
    var surfaceOpacity = pick(s.surfaceOpacity, ["opaque", "dim"], "opaque");
    var radius = canonicalBorderRadius(s.borderRadius);
    var notifyPosition = pick(s.notifyPosition, ["auto", "top", "bottom"], "auto");
    var osdPosition = pick(s.osdPosition, ["auto", "top", "bottom"], "auto");
    var workspaceStyle = pick(s.workspaceStyle, ["numbers", "pills"], "numbers");
    var trayMode = pick(s.trayMode, ["normal", "drawer"], "normal");
    var timerProgress = typeof s.timerProgress === "boolean" ? s.timerProgress : true;
    var textModules = canonicalTextModules(s.textModules);

    document.getElementById("set-barPosition").value = barPosition;
    var opacityInput = document.getElementById("set-surfaceOpacity");
    opacityInput.checked = surfaceOpacity === "dim";
    setSwitchState("surfaceOpacity-state", surfaceOpacity === "dim" ? "On" : "Off");

    document.getElementById("set-borderRadius").value = String(radius);
    document.getElementById("borderRadius-value").textContent = radius + " px";

    document.getElementById("set-notifyPosition").value = notifyPosition;
    document.getElementById("set-osdPosition").value = osdPosition;
    document.getElementById("set-workspaceStyle").value = workspaceStyle;
    document.getElementById("set-trayMode").value = trayMode;
    document.getElementById("set-mediaDisplay").value = s.mediaCompact ? "icon" : "title";
    document.getElementById("set-textModules").value =
      textModules.length === TEXT_MODULE_IDS.length ? "yes" : "no";

    var timerInput = document.getElementById("set-timerProgress");
    timerInput.checked = timerProgress;
    setSwitchState("timerProgress-state", timerProgress ? "On" : "Off");

    document.getElementById("set-mediaPlayer").value = typeof s.mediaPlayer === "string" ? s.mediaPlayer : "";
  }

  function buildModuleRow(item, inDisabledTray) {
    var row = document.createElement("div");
    row.className = "b-row" + (item.enabled ? "" : " is-disabled");
    row.dataset.module = item.id;
    row.dataset.enabled = item.enabled ? "true" : "false";
    row.draggable = true;
    row.setAttribute("role", "listitem");

    var enabled = document.createElement("input");
    enabled.type = "checkbox";
    enabled.className = "b-row-check";
    enabled.id = "module-enabled-" + item.id;
    enabled.checked = item.enabled;
    enabled.dataset.module = item.id;
    enabled.dataset.field = "enabled";
    enabled.setAttribute("aria-label", "Enable " + item.id + " module");
    row.appendChild(enabled);

    if (inDisabledTray) {
      var staticName = document.createElement("span");
      staticName.className = "b-row-name b-row-static";
      var staticId = document.createElement("span");
      staticId.className = "b-mod-id";
      staticId.textContent = item.id;
      staticName.appendChild(staticId);
      row.appendChild(staticName);
      return row;
    }

    var pickButton = document.createElement("button");
    pickButton.type = "button";
    pickButton.className = "b-row-name";
    pickButton.id = "module-pick-" + item.id;
    pickButton.dataset.module = item.id;
    pickButton.setAttribute("aria-pressed", pickedId === item.id ? "true" : "false");
    pickButton.setAttribute("aria-label", "Move " + item.id + ". Press Space or Enter to pick up.");
    pickButton.title = "Drag, or click to pick up";

    var grip = document.createElement("span");
    grip.className = "b-grip";
    grip.setAttribute("aria-hidden", "true");

    var idSpan = document.createElement("span");
    idSpan.className = "b-mod-id";
    idSpan.textContent = item.id;

    pickButton.appendChild(grip);
    pickButton.appendChild(idSpan);
    row.appendChild(pickButton);
    return row;
  }

  function renderModules(focusModuleId) {
    state.modules = normalizeModules(state.modules);
    var active = document.activeElement;
    var activeInList = !!(active && modulesList.contains(active));
    var activeId = activeInList && active.id ? active.id : null;
    modulesList.textContent = "";

    var board = document.createElement("div");
    board.className = "b-board";

    SECTIONS.forEach(function (section) {
      var column = document.createElement("section");
      column.className = "b-column";
      column.dataset.section = section;
      column.tabIndex = 0;
      var headingId = "column-title-" + section;
      var headingText = section.charAt(0).toUpperCase() + section.slice(1);

      var items = state.modules.filter(function (item) {
        return item.enabled && item.section === section;
      });
      var countText = items.length === 1 ? "1 module" : items.length + " modules";
      column.setAttribute("aria-labelledby", headingId);

      var head = document.createElement("header");
      head.className = "b-column-head";
      var heading = document.createElement("h3");
      heading.id = headingId;
      heading.textContent = headingText;
      var count = document.createElement("span");
      count.className = "b-count";
      count.textContent = countText;
      head.appendChild(heading);
      head.appendChild(count);

      var list = document.createElement("div");
      list.className = "b-column-list";
      list.dataset.section = section;
      list.setAttribute("role", "list");
      items.forEach(function (item) {
        list.appendChild(buildModuleRow(item, false));
      });

      var empty = document.createElement("p");
      empty.className = "b-col-empty";
      empty.textContent = "Drop a module here";
      empty.hidden = items.length > 0;
      list.appendChild(empty);

      column.appendChild(head);
      column.appendChild(list);
      board.appendChild(column);
    });
    modulesList.appendChild(board);

    var disabledItems = state.modules.filter(function (item) {
      return !item.enabled;
    });
    var tray = document.createElement("section");
    tray.className = "b-disabled";
    tray.dataset.droppable = "disabled";
    tray.setAttribute("aria-labelledby", "disabled-title");

    var trayHead = document.createElement("header");
    trayHead.className = "b-disabled-head";
    var trayTitle = document.createElement("div");
    trayTitle.className = "b-disabled-title";
    var trayHeading = document.createElement("h3");
    trayHeading.id = "disabled-title";
    trayHeading.textContent = "Disabled";
    var trayCount = document.createElement("span");
    trayCount.className = "b-count";
    trayCount.textContent = disabledItems.length === 1 ? "1 module" : disabledItems.length + " modules";
    trayTitle.appendChild(trayHeading);
    trayTitle.appendChild(trayCount);
    var trayHint = document.createElement("p");
    trayHint.className = "b-disabled-hint";
    trayHint.textContent = "Check a module to enable it. Drop it here to hide it.";
    trayHead.appendChild(trayTitle);
    trayHead.appendChild(trayHint);

    var trayList = document.createElement("div");
    trayList.className = "b-disabled-list";
    trayList.dataset.droppable = "disabled";
    trayList.setAttribute("role", "list");
    disabledItems.forEach(function (item) {
      trayList.appendChild(buildModuleRow(item, true));
    });
    var trayEmpty = document.createElement("p");
    trayEmpty.className = "b-disabled-empty";
    trayEmpty.textContent = "Every module is enabled.";
    trayEmpty.hidden = disabledItems.length > 0;
    trayList.appendChild(trayEmpty);
    tray.appendChild(trayHead);
    tray.appendChild(trayList);
    modulesList.appendChild(tray);

    updatePickUI();

    if (focusModuleId) {
      var movedButton = modulesList.querySelector(
        '.b-column .b-row[data-module="' + focusModuleId + '"] button.b-row-name'
      );
      if (movedButton) {
        movedButton.focus();
        return;
      }
    }
    if (activeId) {
      var restore = document.getElementById(activeId);
      if (restore && modulesList.contains(restore) && !restore.disabled) {
        restore.focus();
      }
    }
  }

  function updatePickUI() {
    if (!modulesList) return;
    modulesList.classList.toggle("is-picking", !!pickedId);
    var rows = modulesList.querySelectorAll(".b-row");
    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      var inTray = !!row.closest(".b-disabled");
      var picked = !!pickedId && row.dataset.module === pickedId && !inTray;
      row.classList.toggle("is-picked", picked);
      var button = row.querySelector("button.b-row-name");
      if (button) {
        button.setAttribute("aria-pressed", picked ? "true" : "false");
        button.title = picked ? "Picked. Click a row or column to drop." : "Drag, or click to pick up";
      }
    }
  }

  function renderDiskPaths() {
    var listEl = document.getElementById("disk-paths-list");
    var paths = Array.isArray(state.settings.diskPaths) ? state.settings.diskPaths : [];
    listEl.textContent = "";

    if (!paths.length) {
      var empty = document.createElement("p");
      empty.className = "b-empty";
      empty.textContent = "No disk paths. The disk card skips the folder scan.";
      listEl.appendChild(empty);
    }

    paths.forEach(function (path, index) {
      var row = document.createElement("div");
      row.className = "b-path-row";
      var label = document.createElement("label");
      label.setAttribute("for", "diskPath-" + index);
      label.textContent = "Path " + (index + 1);
      var input = document.createElement("input");
      input.type = "text";
      input.id = "diskPath-" + index;
      input.value = typeof path === "string" ? path : "";
      input.dataset.pathIndex = String(index);
      input.setAttribute("aria-describedby", "diskPaths-help");
      input.autocomplete = "off";
      input.spellcheck = false;
      input.placeholder = "~/Projects";
      var remove = document.createElement("button");
      remove.type = "button";
      remove.className = "b-btn b-btn-small";
      remove.dataset.removePath = String(index);
      remove.textContent = "Remove";
      remove.setAttribute("aria-label", "Remove path " + (index + 1));
      row.appendChild(label);
      row.appendChild(input);
      row.appendChild(remove);
      listEl.appendChild(row);
    });

    document.getElementById("add-disk-path").disabled = paths.length >= MAX_DISK_PATHS;
    var countEl = document.getElementById("disk-paths-count");
    if (countEl) countEl.textContent = paths.length + " of " + MAX_DISK_PATHS + " paths";
  }

  function renderAll() {
    state.modules = normalizeModules(state.modules);
    syncStaticControls();
    renderDiskPaths();
    renderModules();
    refresh();
  }

  function addDiskPath() {
    if (!Array.isArray(state.settings.diskPaths)) state.settings.diskPaths = [];
    if (state.settings.diskPaths.length >= MAX_DISK_PATHS) return;
    state.settings.diskPaths.push("");
    renderDiskPaths();
    refresh();
    var input = document.getElementById("diskPath-" + (state.settings.diskPaths.length - 1));
    if (input) input.focus();
  }

  function removeDiskPath(index) {
    if (!Array.isArray(state.settings.diskPaths) || isNaN(index)) return;
    if (index < 0 || index >= state.settings.diskPaths.length) return;
    state.settings.diskPaths.splice(index, 1);
    renderDiskPaths();
    refresh();
    var paths = state.settings.diskPaths;
    var next = paths.length ? document.getElementById("diskPath-" + Math.min(index, paths.length - 1)) : null;
    if (!next) next = document.getElementById("add-disk-path");
    if (next) next.focus();
  }

  function findModule(modules, id) {
    for (var i = 0; i < modules.length; i++) {
      if (modules[i].id === id) return modules[i];
    }
    return null;
  }

  function rebuildFromSections(lists) {
    var combined = [];
    SECTIONS.forEach(function (section) {
      lists[section].forEach(function (item, index) {
        item.section = section;
        item.order = index;
        combined.push(item);
      });
    });
    state.modules = normalizeModules(combined);
  }

  function setModuleEnabled(id, enabled) {
    var modules = normalizeModules(state.modules);
    var item = findModule(modules, id);
    if (!item) return false;
    if (item.enabled === !!enabled) return false;
    item.enabled = !!enabled;
    state.modules = normalizeModules(modules);
    pickedId = null;
    renderModules();
    refresh();
    return true;
  }

  function moveModule(id, targetSection, targetIndex) {
    if (!validSection(targetSection)) return false;
    var modules = normalizeModules(state.modules);
    var item = findModule(modules, id);
    if (!item) return false;

    var lists = { left: [], center: [], right: [] };
    modules.forEach(function (candidate) {
      lists[candidate.section].push(candidate);
    });
    var sourceList = lists[item.section];
    var pos = sourceList.indexOf(item);
    if (pos !== -1) sourceList.splice(pos, 1);

    var targetList = lists[targetSection];
    var visible = targetList.filter(function (candidate) {
      return candidate.enabled;
    });
    var index = typeof targetIndex === "number" && isFinite(targetIndex) ? targetIndex : visible.length;
    if (index < 0) index = 0;
    if (index > visible.length) index = visible.length;

    var insertAt;
    if (!visible.length) {
      insertAt = targetList.length;
    } else if (index < visible.length) {
      insertAt = targetList.indexOf(visible[index]);
    } else {
      insertAt = targetList.indexOf(visible[visible.length - 1]) + 1;
    }

    item.enabled = true;
    item.section = targetSection;
    targetList.splice(insertAt, 0, item);
    rebuildFromSections(lists);
    pickedId = null;
    renderModules(id);
    refresh();
    return true;
  }

  function cancelPick(silent) {
    if (!pickedId) return false;
    pickedId = null;
    updatePickUI();
    if (!silent) setStatus("Move cancelled.");
    return true;
  }

  function pickup(id) {
    var item = findModule(normalizeModules(state.modules), id);
    if (!item || !item.enabled) return;
    pickedId = id;
    updatePickUI();
    setStatus("Picked " + id + ". Click a row or column to drop, or press Escape to cancel.");
    var row = modulesList.querySelector('.b-column .b-row[data-module="' + id + '"]');
    var button = row ? row.querySelector("button.b-row-name") : null;
    if (button) button.focus({ preventScroll: true });
  }

  function dropOnRow(targetRow) {
    if (!pickedId || !targetRow) return false;
    var column = targetRow.closest(".b-column");
    if (!column) return false;
    var targetId = targetRow.dataset.module;
    if (targetId === pickedId) {
      cancelPick(false);
      return true;
    }
    var id = pickedId;
    var section = column.dataset.section;
    var list = targetRow.parentElement;
    var rows = Array.prototype.slice.call(list.querySelectorAll(".b-row")).filter(function (row) {
      return row.dataset.module !== id;
    });
    var index = rows.indexOf(targetRow);
    if (index < 0) index = rows.length;
    var moved = moveModule(id, section, index);
    if (moved) setStatus("Moved " + id + " to " + section + " before " + targetId + ".");
    return moved;
  }

  function dropOnColumn(column) {
    if (!pickedId || !column) return false;
    var id = pickedId;
    var section = column.dataset.section;
    if (!validSection(section)) return false;
    var moved = moveModule(id, section);
    if (moved) setStatus("Moved " + id + " to " + section + ".");
    return moved;
  }

  function dropOnTray() {
    if (!pickedId) return false;
    var id = pickedId;
    if (setModuleEnabled(id, false)) {
      setStatus("Moved " + id + " to disabled.");
      return true;
    }
    return false;
  }

  function handleSettingChange(el) {
    var key = el.dataset.setting;
    if (key === "surfaceOpacity") {
      state.settings.surfaceOpacity = el.checked ? "dim" : "opaque";
      setSwitchState("surfaceOpacity-state", el.checked ? "On" : "Off");
      refresh();
      return;
    }
    if (key === "mediaDisplay") {
      state.settings.mediaCompact = el.value === "icon";
      refresh();
      return;
    }
    if (key === "textModules") {
      state.settings.textModules = el.value === "yes" ? TEXT_MODULE_IDS.slice() : [];
      refresh();
      return;
    }
    if (key === "timerProgress") {
      state.settings.timerProgress = el.checked;
      setSwitchState("timerProgress-state", el.checked ? "On" : "Off");
      refresh();
      return;
    }
    if (key === "borderRadius") {
      var radius = canonicalBorderRadius(parseInt(el.value, 10));
      state.settings.borderRadius = radius;
      document.getElementById("borderRadius-value").textContent = radius + " px";
      refresh();
      return;
    }
    if (el.type === "checkbox") {
      state.settings[key] = el.checked;
    } else {
      state.settings[key] = el.value;
    }
    refresh();
  }

  function handleSettingInput(el) {
    if (el.id === "set-borderRadius") {
      var radius = canonicalBorderRadius(parseInt(el.value, 10));
      state.settings.borderRadius = radius;
      document.getElementById("borderRadius-value").textContent = radius + " px";
      refresh();
      return;
    }
    if (el.id === "set-mediaPlayer") {
      state.settings.mediaPlayer = el.value;
      refresh();
      return;
    }
    if (el.dataset && el.dataset.pathIndex !== undefined) {
      var index = parseInt(el.dataset.pathIndex, 10);
      if (isNaN(index)) return;
      if (!Array.isArray(state.settings.diskPaths)) state.settings.diskPaths = [];
      state.settings.diskPaths[index] = el.value;
      refresh();
    }
  }

  function copyTextFallback(text) {
    var area = document.createElement("textarea");
    area.value = text;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.top = "0";
    area.style.left = "-9999px";
    area.style.opacity = "0";
    var previous = document.activeElement;
    dialogEl.appendChild(area);
    area.select();
    var ok = false;
    try {
      ok = document.execCommand("copy");
    } catch (err) {
      ok = false;
    }
    area.remove();
    previous.focus({ preventScroll: true });
    return ok;
  }

  function flashCopyLabel(copied) {
    var button = document.getElementById("copy-json");
    var label = document.getElementById("copy-json-label");
    window.clearTimeout(copyTimer);
    label.textContent = copied ? "Copied" : "Copy failed";
    button.classList.toggle("is-copied", copied);
    setStatus(copied ? "Copied layout.json to the clipboard." : "Could not copy. Open JSON and copy it manually.");
    copyTimer = window.setTimeout(function () {
      label.textContent = "Copy JSON";
      button.classList.remove("is-copied");
    }, 1600);
  }

  function copyJson() {
    var text = currentJson;
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(function () {
        flashCopyLabel(true);
      }, function () {
        flashCopyLabel(copyTextFallback(text));
      });
    } else {
      flashCopyLabel(copyTextFallback(text));
    }
  }

  function downloadJson() {
    var blob = new Blob([currentJson], { type: "application/json" });
    var url = URL.createObjectURL(blob);
    var link = document.createElement("a");
    link.href = url;
    link.download = "layout.json";
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    window.setTimeout(function () {
      URL.revokeObjectURL(url);
    }, 1000);
    setStatus("Downloaded layout.json.");
  }

  function resetDefaults() {
    pickedId = null;
    draggingId = null;
    state = clone(defaultLayout);
    state.modules = normalizeModules(state.modules);
    renderAll();
    setStatus("Restored the default layout.");
  }

  /* ------------------------------------------------------------ dialog */
  function openBuilder() {
    if (!dialogEl) return;
    if (typeof dialogEl.showModal === "function") {
      if (!dialogEl.open) dialogEl.showModal();
    } else {
      dialogEl.setAttribute("open", "");
    }
    document.body.classList.add("b-modal-open");
  }

  function handleBuilderClosed() {
    document.body.classList.remove("b-modal-open");
    if (pickedId) cancelPick(true);
    if (openButton) openButton.focus();
  }

  function closeBuilder() {
    if (!dialogEl) return;
    if (typeof dialogEl.close === "function" && dialogEl.open) {
      dialogEl.close();
    } else {
      dialogEl.removeAttribute("open");
      handleBuilderClosed();
    }
  }

  if (dialogEl) {
    dialogEl.addEventListener("cancel", function (event) {
      if (pickedId) {
        event.preventDefault();
        cancelPick(false);
      }
    });
    dialogEl.addEventListener("close", handleBuilderClosed);
  }
  if (closeButton) closeButton.addEventListener("click", closeBuilder);
  if (openButton) openButton.addEventListener("click", openBuilder);

  /* ------------------------------------------------------- drag & drop */
  function clearDropHints() {
    modulesList.querySelectorAll(".is-drop-target, .is-drop-empty, .drop-before, .drop-after").forEach(function (el) {
      el.classList.remove("is-drop-target", "is-drop-empty", "drop-before", "drop-after");
    });
  }

  function clearDrag() {
    draggingId = null;
    clearDropHints();
    modulesList.querySelectorAll(".b-row.is-dragging").forEach(function (row) {
      row.classList.remove("is-dragging");
    });
    document.documentElement.classList.remove("b-dragging");
  }

  function insertionIndex(list, clientY) {
    var rows = Array.prototype.slice.call(list.querySelectorAll(".b-row:not(.is-dragging)"));
    var index = rows.length;
    for (var i = 0; i < rows.length; i++) {
      var rect = rows[i].getBoundingClientRect();
      if (clientY < rect.top + rect.height / 2) {
        index = i;
        break;
      }
    }
    return { index: index, rows: rows };
  }

  function markDropList(list, clientY) {
    var info = insertionIndex(list, clientY);
    if (!info.rows.length) {
      list.classList.add("is-drop-empty");
    } else if (info.index < info.rows.length) {
      info.rows[info.index].classList.add("drop-before");
    } else {
      info.rows[info.rows.length - 1].classList.add("drop-after");
    }
    return info;
  }

  modulesList.addEventListener("dragstart", function (event) {
    var row = event.target && event.target.closest ? event.target.closest(".b-row") : null;
    if (!row) return;
    if (pickedId) {
      pickedId = null;
      updatePickUI();
    }
    draggingId = row.dataset.module;
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      try {
        event.dataTransfer.setData("text/plain", draggingId);
      } catch (err) {
        /* Some browsers restrict custom drag data; draggingId still works. */
      }
    }
    row.classList.add("is-dragging");
    document.documentElement.classList.add("b-dragging");
  });

  modulesList.addEventListener("dragenter", function (event) {
    if (!draggingId || !event.target || !event.target.closest) return;
    var column = event.target.closest(".b-column");
    var tray = event.target.closest(".b-disabled");
    if (column || tray) event.preventDefault();
  });

  modulesList.addEventListener("dragover", function (event) {
    if (!draggingId || !event.target || !event.target.closest) return;
    var column = event.target.closest(".b-column");
    if (column) {
      event.preventDefault();
      if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
      clearDropHints();
      column.classList.add("is-drop-target");
      var list = column.querySelector(".b-column-list");
      if (list) markDropList(list, event.clientY);
      return;
    }
    var tray = event.target.closest(".b-disabled");
    if (tray) {
      event.preventDefault();
      if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
      clearDropHints();
      tray.classList.add("is-drop-target");
    }
  });

  modulesList.addEventListener("dragleave", function (event) {
    if (!draggingId) return;
    if (!modulesList.contains(event.relatedTarget)) clearDropHints();
  });

  modulesList.addEventListener("drop", function (event) {
    if (!draggingId || !event.target || !event.target.closest) return;
    var column = event.target.closest(".b-column");
    var tray = event.target.closest(".b-disabled");
    if (!column && !tray) return;
    event.preventDefault();
    var id = draggingId;
    if (column) {
      var section = column.dataset.section;
      var list = column.querySelector(".b-column-list");
      var info = list ? insertionIndex(list, event.clientY) : { index: 0 };
      clearDrag();
      if (moveModule(id, section, info.index)) {
        setStatus("Moved " + id + " to " + section + ".");
      }
      return;
    }
    clearDrag();
    if (setModuleEnabled(id, false)) {
      setStatus("Moved " + id + " to disabled.");
    }
  });

  modulesList.addEventListener("dragend", function () {
    clearDrag();
  });

  /* ------------------------------------------------- click & keyboard move */
  modulesList.addEventListener("click", function (event) {
    var target = event.target;
    if (!target || !target.closest) return;
    if (target.closest("input, select, textarea")) return;
    var row = target.closest(".b-row");
    var column = target.closest(".b-column");
    var tray = target.closest(".b-disabled");

    if (pickedId) {
      if (column && row) {
        event.preventDefault();
        dropOnRow(row);
        return;
      }
      if (column) {
        event.preventDefault();
        dropOnColumn(column);
        return;
      }
      if (tray) {
        event.preventDefault();
        dropOnTray(tray);
      }
      return;
    }

    if (row && column && target.closest(".b-row-name")) {
      event.preventDefault();
      pickup(row.dataset.module);
    }
  });

  modulesList.addEventListener("keydown", function (event) {
    if (!pickedId) return;
    if (event.key !== " " && event.key !== "Enter" && event.key !== "Spacebar") return;
    var target = event.target;
    if (target && target.classList && target.classList.contains("b-column")) {
      event.preventDefault();
      dropOnColumn(target);
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && pickedId) {
      event.preventDefault();
      event.stopPropagation();
      cancelPick(false);
    }
  }, true);

  /* -------------------------------------------------------- delegation */
  document.addEventListener("change", function (event) {
    var el = event.target;
    if (el.dataset && el.dataset.setting) {
      handleSettingChange(el);
      return;
    }
    if (el.dataset && el.dataset.module && el.dataset.field === "enabled") {
      if (setModuleEnabled(el.dataset.module, el.checked)) {
        setStatus(el.checked ? "Enabled " + el.dataset.module + "." : "Moved " + el.dataset.module + " to disabled.");
      }
    }
  });

  document.addEventListener("input", function (event) {
    var el = event.target;
    if (el.dataset && el.dataset.setting) {
      handleSettingInput(el);
      return;
    }
    if (el.dataset && el.dataset.pathIndex !== undefined) {
      handleSettingInput(el);
    }
  });

  document.addEventListener("click", function (event) {
    var target = event.target && event.target.closest ? event.target.closest("button") : null;
    if (!target) return;
    if (target.id === "copy-json") {
      copyJson();
      return;
    }
    if (target.id === "download-json") {
      downloadJson();
      return;
    }
    if (target.id === "reset-defaults") {
      resetDefaults();
      return;
    }
    if (target.id === "add-disk-path") {
      addDiskPath();
      return;
    }
    if (target.dataset && target.dataset.removePath !== undefined) {
      removeDiskPath(parseInt(target.dataset.removePath, 10));
    }
  });

  renderAll();
  openBuilder();
})();
