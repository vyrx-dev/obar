"""Shared page order and compatibility route tables for the website tools."""

from __future__ import annotations

# Exact canonical navigation and documentation pager order.
CANONICAL_PAGES = [
    ("index.html", "Overview", "Start"),
    ("installation.html", "Installation", "Start"),
    ("configuration.html", "Configuration", "Use"),
    ("modules.html", "Modules", "Use"),
    ("commands.html", "Commands", "Use"),
    ("notifications-osd.html", "Notifications & OSD", "Use"),
    ("troubleshooting.html", "Troubleshooting", "Help"),
    ("contributing.html", "Contributing", "Develop"),
]

# The documentation pager begins with Installation and ends with Contributing.
DOC_PAGES = [page for page in CANONICAL_PAGES if page[0] != "index.html"]

# Minimal compatibility routes kept outside navigation, pager and Markdown.
COMPAT_PAGES = {
    "blur.html": {
        "target": "configuration.html#translucency",
        "fragments": {
            "dim-mode": "configuration.html#translucency",
            "regions": "configuration.html#translucency",
            "namespaces": "configuration.html#namespaces",
            "niri": "configuration.html#niri",
            "hyprland": "configuration.html#hyprland",
            "opacity-warning": "configuration.html#translucency",
            "checklist": "configuration.html#translucency",
        },
    },
    "battery-power.html": {
        "target": "modules.html#module-battery",
        "fragments": {
            "monitoring": "modules.html#module-battery",
            "popover": "modules.html#module-battery",
            "profiles": "modules.html#battery-profiles",
            "threshold": "modules.html#battery-threshold",
            "sysfs": "modules.html#battery-threshold",
            "upower": "modules.html#battery-threshold",
            "udev": "modules.html#battery-udev",
            "persistence": "modules.html#battery-udev",
            "degradation": "modules.html#battery-degradation",
            "verify": "modules.html#battery-verify",
        },
    },
    "extending.html": {
        "target": "contributing.html#extending",
        "fragments": {
            "why": "contributing.html#extending",
            "anatomy": "contributing.html#extending-anatomy",
            "renderer": "contributing.html#extending-renderer",
            "schema": "contributing.html#extending-schema",
            "bar": "contributing.html#extending-bar",
            "input": "contributing.html#extending-input",
            "backend": "contributing.html#extending-backend",
            "tests": "contributing.html#extending-tests",
            "checklist": "contributing.html#extending-checklist",
        },
    },
}

# Sorted expected screenshots in website/assets/screenshots.
SCREENSHOTS = [
    "bar-center.png",
    "bar-left.png",
    "bar-right.png",
    "bar.png",
    "hero-battery-mobile.png",
    "hero-battery.png",
    "menu-battery.png",
    "menu-layout.png",
    "menu-media.png",
    "menu-volume.png",
    "menu-wifi.png",
    "notification-strip.png",
    "osd-states.png",
    "pill-expanded.png",
    "pill-media.png",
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

FUNDING_URLS = [
    "https://github.com/sponsors/vyrx-dev",
    "https://ko-fi.com/vyrxx",
    "https://buymeacoffee.com/vyrx",
    "https://paypal.me/vyrxxx",
]

BASE_URL = "https://vyrx-dev.github.io/obar/"
