#include <cstdio>
#include <cstring>

namespace {
constexpr const char* kVersion = "0.1.0-dev";
}

int main(int argc, char** argv) {
  for (int i = 1; i < argc; ++i) {
    if (std::strcmp(argv[i], "--version") == 0) {
      std::printf("obar %s\n", kVersion);
      return 0;
    }
  }

  std::fprintf(stderr, "obar %s starting (Wayland backend not implemented yet)\n", kVersion);
  return 0;
}
