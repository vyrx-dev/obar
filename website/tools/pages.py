"""Shared page order, required anchors and asset tables for the website tools."""

from __future__ import annotations

# Exact canonical navigation and documentation pager order.
CANONICAL_PAGES = [
    ("index.html", "Overview", "Start"),
    ("installation.html", "Installation", "Start"),

    ("configuration.html", "Configuration", "Customize"),
    ("modules.html", "Modules", "Customize"),
    ("commands.html", "Commands", "Customize"),

    ("blur.html", "Blur & transparency", "Features"),
    ("notifications-osd.html", "Notifications & OSD", "Features"),
    ("battery-power.html", "Battery & power", "Features"),

    ("troubleshooting.html", "Troubleshooting", "Help"),

    ("extending.html", "Extending obar", "Develop"),
    ("contributing.html", "Contributing", "Develop"),
]

# The documentation pager follows the ten documentation pages in sidebar order.
DOC_PAGES = [
    page for page in CANONICAL_PAGES
    if page[0] != "index.html"
]

# Redirect routes were folded back into canonical pages.
COMPAT_PAGES = {}

# Restored and retained deep-link fragments that must resolve on every page.
REQUIRED_FRAGMENTS = {
    "index.html": [
        "hero-title", "demo", "resources", "planned",
        "supporters", "supporters-title",
    ],
    "installation.html": [
        "requirements", "go", "nix", "releases", "setup", "launching",
        "niri", "other-compositors", "first-steps", "services",
    ],
    "configuration.html": [
        "file", "reference", "view-settings", "theming", "module-settings",
        "media-settings", "layout-editor", "layout-figure", "module-rows",
        "gestures", "placement", "translucency",
        "dim-mode", "namespaces", "niri", "hyprland",
        "live-reload", "example", "top-level", "flags", "ipc",
    ],
    "modules.html": [
        "anatomy", "anatomy-figure", "reference",
        "module-workspaces", "module-media", "module-recording", "module-tray",
        "module-updates", "module-nix", "module-cpu", "module-memory",
        "module-disk", "module-ai", "module-github", "module-bluetooth",
        "module-wifi", "module-volume", "volume-figure", "module-battery",
        "battery-figure", "module-clock", "module-wallpaper",
        "battery-profiles", "battery-threshold", "battery-udev",
        "battery-degradation", "battery-verify",
    ],
    "commands.html": [
        "flags", "ipc", "open-menu", "obar-ipc", "bindings",
    ],
    "blur.html": [
        "dim-mode", "regions", "namespaces", "niri", "hyprland",
        "opacity-warning", "checklist",
    ],
    "notifications-osd.html": [
        "daemon", "toast-behavior", "toast-figure", "center", "native",
        "osd", "osd-figure", "external-brightness", "placement", "ipc",
    ],
    "battery-power.html": [
        "battery-popover-figure", "monitoring", "popover", "profiles", "threshold",
        "sysfs", "upower", "udev", "persistence", "degradation", "verify",
    ],
    "troubleshooting.html": [
        "missing-modules", "fonts", "workspaces", "notify-conflict",
        "blur-halo", "charge-limit", "github", "ai", "tray", "outputs",
        "reset", "report",
    ],
    "extending.html": [
        "why", "anatomy", "renderer", "schema", "bar", "input", "backend",
        "tests", "checklist",
    ],
    "contributing.html": [
        "documentation", "architecture", "packages",
        "extending", "extending-anatomy", "extending-renderer",
        "extending-schema", "extending-bar", "extending-input",
        "extending-backend", "extending-tests", "extending-checklist",
        "invariants", "build", "skills", "verification", "benchmarks", "testing",
        "licensing", "workflow",
    ],
}

# Byte-for-byte identity for the 1080p launch walkthrough media.
# Shallow deployment checkouts may omit old git objects, so the
# checker verifies these hashes directly.
DEMO_ASSETS = {
    "assets/obar.mp4":
        "dddafb72e240912d7a3c9c327be8dc31f6fcd8cf0747dfb52553139295c67517",
    "assets/obar.vtt":
        "d6ae0e05cdbe6b8d7cf460627c03e3571f4b3d8a620b3927e80e7b1952b188a1",
    "assets/poster.webp":
        "d91f6cc5ad62e795c4193fa718525ed5673d570c7228a260b0255f6c8f43c02c",
}

# Sorted expected screenshots in website/assets/screenshots.
SCREENSHOTS = [
    "bar-center.png",
    "bar-left.png",
    "bar-right.png",
    "bar.png",
    "hero-battery-mobile.png",
    "hero-battery.png",
    "menu-ai.png",
    "menu-battery.png",
    "menu-bluetooth.png",
    "menu-calendar.png",
    "menu-cpu.png",
    "menu-disk.png",
    "menu-github.png",
    "menu-layout.png",
    "menu-media.png",
    "menu-memory.png",
    "menu-timer.png",
    "menu-updates.png",
    "menu-volume.png",
    "menu-wifi.png",
    "notification-strip.png",
    "osd-states.png",
]

MODULE_IDS = [
    "workspaces", "media", "recording", "tray", "updates",
    "cpu", "memory", "disk", "ai", "github",
    "bluetooth", "wifi", "volume", "battery", "clock",
]

TEXT_MODULE_IDS = [
    "cpu", "memory", "disk", "ai", "github",
    "wifi", "volume", "battery", "bluetooth", "updates",
]

LABEL_MODULE_IDS = [
    "cpu", "memory", "disk", "ai", "github",
    "wifi", "battery", "bluetooth", "updates",
]

FUNDING_URLS = [
    "https://github.com/sponsors/vyrx-dev",
    "https://ko-fi.com/vyrxx",
    "https://buymeacoffee.com/vyrx",
    "https://paypal.me/vyrxxx",
]

BASE_URL = "https://vyrx-dev.github.io/obar/"
