#include <csignal>
#include <cstdio>
#include <cstring>

#include "app/application.h"

namespace {

constexpr const char* kVersion = "0.1.0-dev";

void printHelp() {
  std::printf("Usage: obar [options]\n"
              "\n"
              "A minimal Wayland layer-shell bar for niri and sway.\n"
              "\n"
              "Options:\n"
              "  -h, --help     Show this help and exit\n"
              "  -v, --version  Show the version and exit\n");
}

} // namespace

int main(int argc, char** argv) {
  for (int i = 1; i < argc; ++i) {
    if (std::strcmp(argv[i], "--version") == 0 || std::strcmp(argv[i], "-v") == 0) {
      std::printf("obar %s\n", kVersion);
      return 0;
    }
    if (std::strcmp(argv[i], "--help") == 0 || std::strcmp(argv[i], "-h") == 0) {
      printHelp();
      return 0;
    }

    std::fprintf(stderr, "obar: unknown option '%s'\n\n", argv[i]);
    printHelp();
    return 2;
  }

  // A compositor restart can close IPC sockets at any time. Ignore SIGPIPE
  // process-wide so a write to a vanished peer cannot terminate the bar; socket
  // writes additionally use MSG_NOSIGNAL.
  std::signal(SIGPIPE, SIG_IGN);

  obar::Application application;
  return application.run();
}
