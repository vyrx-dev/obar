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
  var previewCaption = document.getElementById("preview-caption");
  var previewSections = {
    left: document.getElementById("preview-left"),
    center: document.getElementById("preview-center"),
    right: document.getElementById("preview-right")
  };
  var codeEl = document.getElementById("layout-json");
  var statusEl = document.getElementById("builder-status");
  var modulesList = document.getElementById("modules-list");

  var defaultLayout = clone(JSON.parse(codeEl.textContent));
  defaultLayout.modules = normalizeModules(defaultLayout.modules);
  var state = clone(defaultLayout);
  var currentJson = "";
  var copyTimer = null;

  function clone(value) {
    return JSON.parse(JSON.stringify(value));
  }

  function setStatus(text) {
    if (statusEl) statusEl.textContent = text;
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

  function resolveOverlay(position, barPosition) {
    if (position === "top" || position === "bottom") return position;
    return barPosition === "top" ? "bottom" : "top";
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

    previewSections.left.textContent = "";
    previewSections.center.textContent = "";
    previewSections.right.textContent = "";
    layout.modules.forEach(function (item) {
      if (!item.enabled) return;
      previewSections[item.section].appendChild(buildPreviewModule(item.id, s));
    });

    var notifyText = s.notifyPosition === "auto" ? "auto (" + notifyEdge + ")" : s.notifyPosition;
    var osdText = s.osdPosition === "auto" ? "auto (" + osdEdge + ")" : s.osdPosition;
    previewCaption.textContent =
      "Bar " + s.barPosition +
      " · " + (s.surfaceOpacity === "dim" ? "dim 85%" : "opaque") +
      " · radius " + s.borderRadius + " px" +
      " · notifications " + notifyText +
      " · OSD " + osdText;
  }

  function refresh() {
    var layout = buildLayout();
    currentJson = JSON.stringify(layout, null, 2);
    codeEl.textContent = currentJson;
    renderPreview(layout);
  }

  function syncTextCheckboxes() {
    var canonical = canonicalTextModules(state.settings.textModules);
    document.querySelectorAll('input[data-setting="textModules"]').forEach(function (input) {
      input.checked = canonical.indexOf(input.dataset.value) !== -1;
    });
  }

  function syncStaticControls() {
    var s = state.settings || {};
    document.getElementById("set-barPosition").value = pick(s.barPosition, ["bottom", "top"], "bottom");
    document.getElementById("set-surfaceOpacity").value = pick(s.surfaceOpacity, ["opaque", "dim"], "opaque");
    var radius = canonicalBorderRadius(s.borderRadius);
    document.getElementById("set-borderRadius").value = String(radius);
    document.getElementById("borderRadius-value").textContent = radius + " px";
    document.getElementById("set-notifyPosition").value = pick(s.notifyPosition, ["auto", "top", "bottom"], "auto");
    document.getElementById("set-osdPosition").value = pick(s.osdPosition, ["auto", "top", "bottom"], "auto");
    document.getElementById("set-workspaceStyle").value = pick(s.workspaceStyle, ["numbers", "pills"], "numbers");
    document.getElementById("set-trayMode").value = pick(s.trayMode, ["normal", "drawer"], "normal");
    document.getElementById("set-mediaCompact").checked = !!s.mediaCompact;
    document.getElementById("set-timerProgress").checked = typeof s.timerProgress === "boolean" ? s.timerProgress : true;
    document.getElementById("set-mediaPlayer").value = typeof s.mediaPlayer === "string" ? s.mediaPlayer : "";
  }

  function buildModuleRow(item, index, count, section, textSet) {
    var row = document.createElement("div");
    row.className = "b-module-row" + (item.enabled ? "" : " is-disabled");
    row.dataset.module = item.id;

    var nameLabel = document.createElement("label");
    nameLabel.className = "b-mod-title";
    nameLabel.setAttribute("for", "module-enabled-" + item.id);
    var enabled = document.createElement("input");
    enabled.type = "checkbox";
    enabled.id = "module-enabled-" + item.id;
    enabled.checked = item.enabled;
    enabled.dataset.module = item.id;
    enabled.dataset.field = "enabled";
    enabled.setAttribute("aria-label", "Enable " + item.id + " module");
    var idSpan = document.createElement("span");
    idSpan.className = "b-mod-id";
    idSpan.textContent = item.id;
    nameLabel.appendChild(enabled);
    nameLabel.appendChild(idSpan);

    var sectionSelect = document.createElement("select");
    sectionSelect.className = "b-small b-mod-section";
    sectionSelect.id = "module-section-" + item.id;
    sectionSelect.dataset.module = item.id;
    sectionSelect.dataset.field = "section";
    sectionSelect.setAttribute("aria-label", "Section for " + item.id);
    SECTIONS.forEach(function (name) {
      var option = document.createElement("option");
      option.value = name;
      option.textContent = name;
      sectionSelect.appendChild(option);
    });
    sectionSelect.value = item.section;

    var textCell = document.createElement("div");
    textCell.className = "b-mod-text-cell";
    if (TEXT_MODULE_IDS.indexOf(item.id) !== -1) {
      var textLabel = document.createElement("label");
      textLabel.className = "b-text-toggle";
      textLabel.setAttribute("for", "module-text-" + item.id);
      var textInput = document.createElement("input");
      textInput.type = "checkbox";
      textInput.id = "module-text-" + item.id;
      textInput.checked = textSet.indexOf(item.id) !== -1;
      textInput.dataset.setting = "textModules";
      textInput.dataset.value = item.id;
      textInput.setAttribute("aria-label", "Text label for " + item.id);
      var textSpan = document.createElement("span");
      textSpan.textContent = "Text";
      textLabel.appendChild(textInput);
      textLabel.appendChild(textSpan);
      textCell.appendChild(textLabel);
    } else {
      var na = document.createElement("span");
      na.className = "b-na";
      na.textContent = "icon";
      na.title = "This module always uses its glyph";
      textCell.appendChild(na);
    }

    var orderCell = document.createElement("div");
    orderCell.className = "b-order";
    var up = document.createElement("button");
    up.type = "button";
    up.className = "b-move";
    up.id = "module-up-" + item.id;
    up.dataset.module = item.id;
    up.dataset.field = "up";
    up.textContent = "↑";
    up.disabled = index === 0;
    up.title = "Move earlier";
    up.setAttribute("aria-label", "Move " + item.id + " earlier in " + section);
    var down = document.createElement("button");
    down.type = "button";
    down.className = "b-move";
    down.id = "module-down-" + item.id;
    down.dataset.module = item.id;
    down.dataset.field = "down";
    down.textContent = "↓";
    down.disabled = index === count - 1;
    down.title = "Move later";
    down.setAttribute("aria-label", "Move " + item.id + " later in " + section);
    orderCell.appendChild(up);
    orderCell.appendChild(down);

    row.appendChild(nameLabel);
    row.appendChild(sectionSelect);
    row.appendChild(textCell);
    row.appendChild(orderCell);
    return row;
  }

  function renderModules() {
    state.modules = normalizeModules(state.modules);
    var active = document.activeElement;
    var activeId = active && active.id ? active.id : null;
    var textSet = canonicalTextModules(state.settings.textModules);
    modulesList.textContent = "";

    SECTIONS.forEach(function (section) {
      var group = document.createElement("div");
      group.className = "b-module-group";
      var label = document.createElement("span");
      label.textContent = section;
      group.appendChild(label);
      modulesList.appendChild(group);

      var items = state.modules.filter(function (item) {
        return item.section === section;
      });
      items.forEach(function (item, index) {
        modulesList.appendChild(buildModuleRow(item, index, items.length, section, textSet));
      });
    });

    if (activeId) {
      var restore = document.getElementById(activeId);
      if (restore && !restore.disabled) restore.focus();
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
    syncTextCheckboxes();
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

  function setModuleEnabled(id, enabled) {
    state.modules = normalizeModules(state.modules);
    var item = null;
    state.modules.forEach(function (candidate) {
      if (candidate.id === id) item = candidate;
    });
    if (!item) return;
    item.enabled = !!enabled;
    var row = modulesList.querySelector('.b-module-row[data-module="' + id + '"]');
    if (row) row.classList.toggle("is-disabled", !item.enabled);
    refresh();
  }

  function moveModuleToSection(id, targetSection) {
    if (!validSection(targetSection)) return;
    var modules = normalizeModules(state.modules);
    var item = null;
    modules.forEach(function (candidate) {
      if (candidate.id === id) item = candidate;
    });
    if (!item || item.section === targetSection) return;
    var others = modules.filter(function (candidate) {
      return candidate.id !== id;
    });
    var maxOrder = -1;
    others.forEach(function (candidate) {
      if (candidate.section === targetSection && candidate.order > maxOrder) {
        maxOrder = candidate.order;
      }
    });
    item.section = targetSection;
    item.order = maxOrder + 1;
    state.modules = normalizeModules(others.concat([item]));
    renderModules();
    refresh();
  }

  function moveModuleBy(id, delta) {
    var modules = normalizeModules(state.modules);
    var item = null;
    modules.forEach(function (candidate) {
      if (candidate.id === id) item = candidate;
    });
    if (!item) return;
    var sectionItems = modules.filter(function (candidate) {
      return candidate.section === item.section;
    });
    var index = sectionItems.indexOf(item);
    var targetIndex = index + delta;
    if (targetIndex < 0 || targetIndex >= sectionItems.length) return;
    var other = sectionItems[targetIndex];
    var swap = item.order;
    item.order = other.order;
    other.order = swap;
    state.modules = normalizeModules(modules);
    renderModules();
    refresh();
  }

  function handleSettingChange(el) {
    var key = el.dataset.setting;
    if (key === "textModules") {
      var list = Array.isArray(state.settings.textModules) ? state.settings.textModules.slice() : [];
      var id = el.dataset.value;
      var index = list.indexOf(id);
      if (el.checked && index === -1) list.push(id);
      if (!el.checked && index !== -1) list.splice(index, 1);
      state.settings.textModules = canonicalTextModules(list);
      syncTextCheckboxes();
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
    document.body.appendChild(area);
    area.select();
    var ok = false;
    try {
      ok = document.execCommand("copy");
    } catch (err) {
      ok = false;
    }
    document.body.removeChild(area);
    return ok;
  }

  function flashCopyLabel(copied) {
    var button = document.getElementById("copy-json");
    var label = document.getElementById("copy-json-label");
    window.clearTimeout(copyTimer);
    label.textContent = copied ? "Copied" : "Copy failed";
    button.classList.toggle("is-copied", copied);
    setStatus(copied ? "Copied layout.json to the clipboard." : "Could not copy. Open the generated JSON and copy it manually.");
    copyTimer = window.setTimeout(function () {
      label.textContent = "Copy layout.json";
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
    state = clone(defaultLayout);
    state.modules = normalizeModules(state.modules);
    renderAll();
    setStatus("Restored the default layout.");
  }

  document.addEventListener("change", function (event) {
    var el = event.target;
    if (el.dataset && el.dataset.setting) {
      handleSettingChange(el);
      return;
    }
    if (el.dataset && el.dataset.module && el.dataset.field === "enabled") {
      setModuleEnabled(el.dataset.module, el.checked);
      return;
    }
    if (el.dataset && el.dataset.module && el.dataset.field === "section") {
      moveModuleToSection(el.dataset.module, el.value);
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
      return;
    }
    if (target.dataset && target.dataset.module && target.dataset.field === "up") {
      moveModuleBy(target.dataset.module, -1);
      return;
    }
    if (target.dataset && target.dataset.module && target.dataset.field === "down") {
      moveModuleBy(target.dataset.module, 1);
    }
  });

  renderAll();
})();
