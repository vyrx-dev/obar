#include <csignal>
#include <cstdio>
#include <cstring>
#include <optional>
#include <string>
#include <string_view>
#include <utility>

#include "app/application.h"

namespace {

constexpr const char* kVersion = "0.1.0-dev";

void printHelp() {
  std::printf("Usage: obar [options]\n"
              "\n"
              "A minimal Wayland layer-shell bar for niri and sway.\n"
              "\n"
              "Options:\n"
              "  -c, --config <path>  Load configuration from PATH\n"
              "  -h, --help           Show this help and exit\n"
              "  -v, --version        Show the version and exit\n");
}

} // namespace

int main(int argc, char** argv) {
  std::optional<std::string> config_path;

  for (int i = 1; i < argc; ++i) {
    const std::string_view argument(argv[i]);
    if (argument == "--version" || argument == "-v") {
      std::printf("obar %s\n", kVersion);
      return 0;
    }
    if (argument == "--help" || argument == "-h") {
      printHelp();
      return 0;
    }
    if (argument == "-c" || argument == "--config") {
      if (i + 1 >= argc) {
        std::fprintf(stderr, "obar: option '%s' requires a path\n\n", argv[i]);
        printHelp();
        return 2;
      }
      config_path = argv[++i];
      continue;
    }
    if (argument.rfind("--config=", 0) == 0) {
      config_path = std::string(argument.substr(std::string_view("--config=").size()));
      continue;
    }

    std::fprintf(stderr, "obar: unknown option '%s'\n\n", argv[i]);
    printHelp();
    return 2;
  }

  obar::ConfigResult config_result = obar::loadConfig(std::move(config_path));
  if (!config_result.config) {
    std::fprintf(stderr, "obar: config: %s\n", config_result.error.c_str());
    return 2;
  }
  if (config_result.used_defaults) {
    std::fprintf(stderr, "obar: using built-in defaults\n");
  }

  // A compositor restart can close IPC sockets at any time. Ignore SIGPIPE
  // process-wide so a write to a vanished peer cannot terminate the bar; socket
  // writes additionally use MSG_NOSIGNAL.
  std::signal(SIGPIPE, SIG_IGN);

  obar::Application application(std::move(*config_result.config));
  return application.run();
}
