#include <unistd.h>

#include <cmath>
#include <cstdint>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <string>
#include <string_view>

#include "services/system/cpu_stat.h"
#include "services/system/disk_stats.h"
#include "services/system/gib_format.h"
#include "services/system/memory_info.h"
#include "services/system/temp_sensor.h"

namespace {

namespace fs = std::filesystem;

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

void expectNear(double actual, double expected, double tolerance, const char* message) {
  const bool passed = std::abs(actual - expected) <= tolerance;
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  expected %.3f, got %.3f\n", expected, actual);
  }
}

struct TempTree {
  fs::path root;

  TempTree()
      : root(fs::temp_directory_path() /
             ("obar-system-test-" + std::to_string(static_cast<long long>(getpid())))) {
    std::error_code error;
    fs::remove_all(root, error);
    fs::create_directories(root, error);
  }

  ~TempTree() {
    std::error_code error;
    fs::remove_all(root, error);
  }
};

void writeFile(const fs::path& path, std::string_view contents) {
  std::error_code error;
  fs::create_directories(path.parent_path(), error);
  std::ofstream file{path};
  file << contents;
}

void testCpu() {
  const auto aggregate = obar::parseCpuLine("cpu  100 0 50 850 0 0 0 0 0 0", "cpu");
  expect(aggregate.has_value(), "aggregate cpu line parses");
  if (aggregate.has_value()) {
    expect(aggregate->total == 1000, "aggregate total counts all non-guest fields");
    expect(aggregate->idle == 850, "aggregate idle includes iowait");
  }

  expect(!obar::parseCpuLine("cpu0 1 2 3 4", "cpu").has_value(),
         "core row is not accepted as the aggregate");
  expect(obar::parseCpuLine("cpu0 200 0 100 700 0 0 0 0", "cpu0").has_value(),
         "core row parses with its own label");
  expect(!obar::parseCpuLine("cpu bad", "cpu").has_value(), "unreadable counters are rejected");

  const obar::CpuTotals previous{.total = 1000, .idle = 850};
  const obar::CpuTotals current{.total = 2000, .idle = 1600};
  const auto usage = obar::cpuUsageBetween(previous, current);
  expect(usage.has_value(), "usage is computed for a forward delta");
  if (usage.has_value()) {
    expectNear(*usage, 25.0, 0.001, "usage is the busy fraction of the delta");
  }

  expect(!obar::cpuUsageBetween(current, current).has_value(), "zero delta has no usage");
  expect(!obar::cpuUsageBetween(current, previous).has_value(), "backwards counters have no usage");

  const obar::CpuTotals backwards_idle{.total = 3000, .idle = 100};
  const auto clamped = obar::cpuUsageBetween(current, backwards_idle);
  expect(clamped.has_value() && *clamped == 100.0, "backwards idle delta clamps usage to 100");

  const TempTree tree;
  const fs::path stat_path = tree.root / "stat";
  writeFile(stat_path, "cpu  10 0 10 80 0 0 0 0\ncpu0 5 0 5 40 0 0 0 0\n");
  const auto from_file = obar::readCpuTotals(stat_path);
  expect(from_file.has_value() && from_file->total == 100 && from_file->idle == 80,
         "readCpuTotals reads the aggregate fixture line");
}

void testMemory() {
  constexpr std::string_view fixture = "MemTotal:       16384000 kB\n"
                                       "MemFree:         1000000 kB\n"
                                       "MemAvailable:    8192000 kB\n"
                                       "SwapTotal:       2097152 kB\n"
                                       "SwapFree:        1048576 kB\n";
  const auto memory = obar::parseMeminfo(fixture);
  expect(memory.has_value(), "meminfo fixture parses");
  if (memory.has_value()) {
    expect(memory->total_kb == 16384000, "MemTotal is parsed");
    expect(memory->available_kb == 8192000, "MemAvailable is parsed");
    expect(memory->swap_total_kb == 2097152, "SwapTotal is parsed");
    expect(memory->swap_free_kb == 1048576, "SwapFree is parsed");
  }

  expect(!obar::parseMeminfo("MemFree: 1 kB\nMemAvailable: 1 kB\n").has_value(),
         "missing MemTotal is rejected");
  expect(!obar::parseMeminfo("MemTotal: 100 kB\nMemFree: 1 kB\n").has_value(),
         "missing MemAvailable is rejected");
  expect(!obar::parseMeminfo("MemTotal: 0 kB\nMemAvailable: 0 kB\n").has_value(),
         "zero total memory is rejected");
  expect(!obar::parseMeminfo("MemTotal: 100 kB\nMemAvailable: 200 kB\n").has_value(),
         "available greater than total is rejected");

  const auto no_swap = obar::parseMeminfo("MemTotal: 4096 kB\nMemAvailable: 1024 kB\n");
  expect(no_swap.has_value() && no_swap->swap_total_kb == 0 && no_swap->swap_free_kb == 0,
         "swap fields default to zero when missing");

  const TempTree tree;
  const fs::path meminfo_path = tree.root / "meminfo";
  writeFile(meminfo_path, fixture);
  const auto from_file = obar::readMeminfo(meminfo_path);
  expect(from_file.has_value() && from_file->total_kb == 16384000,
         "readMeminfo reads the fixture file");
  expect(!obar::readMeminfo(tree.root / "missing-meminfo").has_value(),
         "missing meminfo file is rejected");
}

void testTemperature() {
  {
    const TempTree tree;
    writeFile(tree.root / "hwmon" / "hwmon0" / "name", "k10temp\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp1_input", "42000\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp1_label", "Tctl\n");
    writeFile(tree.root / "hwmon" / "hwmon1" / "name", "coretemp\n");
    writeFile(tree.root / "hwmon" / "hwmon1" / "temp1_input", "60000\n");
    writeFile(tree.root / "hwmon" / "hwmon1" / "temp1_label", "Package id\n");

    const auto reading = obar::readCpuTemperature(tree.root / "hwmon", tree.root / "thermal");
    expect(reading.has_value(), "k10temp reading is found");
    if (reading.has_value()) {
      expectNear(reading->celsius, 42.0, 0.001, "millidegrees convert to Celsius");
      expect(reading->source.find("k10temp") != std::string::npos,
             "source names the selected hwmon driver");
    }
  }

  {
    const TempTree tree;
    writeFile(tree.root / "hwmon" / "hwmon0" / "name", "k10temp\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp1_input", "0\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp1_label", "Tctl\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp2_input", "39500\n");
    writeFile(tree.root / "hwmon" / "hwmon0" / "temp2_label", "Tdie\n");

    const auto reading = obar::readCpuTemperature(tree.root / "hwmon", tree.root / "thermal");
    expect(reading.has_value(), "zero sensor is skipped");
    if (reading.has_value()) {
      expectNear(reading->celsius, 39.5, 0.001, "next valid sensor is selected");
    }
  }

  {
    const TempTree tree;
    writeFile(tree.root / "thermal" / "thermal_zone3" / "type", "x86_pkg_temp\n");
    writeFile(tree.root / "thermal" / "thermal_zone3" / "temp", "52000\n");
    writeFile(tree.root / "thermal" / "thermal_zone1" / "type", "acpitz\n");
    writeFile(tree.root / "thermal" / "thermal_zone1" / "temp", "61000\n");

    const auto reading = obar::readCpuTemperature(tree.root / "hwmon", tree.root / "thermal", 3);
    expect(reading.has_value(), "preferred thermal zone is read");
    if (reading.has_value()) {
      expectNear(reading->celsius, 52.0, 0.001, "preferred thermal zone value");
      expect(reading->source.find("thermal_zone3") != std::string::npos,
             "preferred thermal source is named");
    }
  }

  {
    const TempTree tree;
    writeFile(tree.root / "thermal" / "thermal_zone0" / "type", "acpitz\n");
    writeFile(tree.root / "thermal" / "thermal_zone0" / "temp", "65000\n");
    writeFile(tree.root / "thermal" / "thermal_zone1" / "type", "cpu-thermal\n");
    writeFile(tree.root / "thermal" / "thermal_zone1" / "temp", "58000\n");
    writeFile(tree.root / "thermal" / "thermal_zone2" / "type", "x86_pkg_temp\n");
    writeFile(tree.root / "thermal" / "thermal_zone2" / "temp", "55000\n");

    const auto reading = obar::readCpuTemperature(tree.root / "hwmon", tree.root / "thermal");
    expect(reading.has_value(), "thermal zone fallback is found");
    if (reading.has_value()) {
      expectNear(reading->celsius, 55.0, 0.001,
                 "x86_pkg_temp is preferred over cpu-thermal and acpitz");
    }
  }

  {
    const TempTree tree;
    fs::create_directories(tree.root / "hwmon");
    fs::create_directories(tree.root / "thermal");
    expect(!obar::readCpuTemperature(tree.root / "hwmon", tree.root / "thermal").has_value(),
           "missing sensors return no reading");
  }
}

void testGibConversion() {
  using obar::formatGib;
  using obar::formatGibFromKib;
  using obar::gibFromBytes;
  using obar::gibFromKib;

  // 6.7 GiB in bytes and KiB. The old 1024^2 divisor rendered these as
  // 6860.7 (bytes) and 6860.7 (KiB / 1024), not as a rounded GiB value.
  constexpr std::uint64_t bytes_6_7_gib = 7194070221;
  constexpr std::uint64_t kib_6_7_gib = 7025459;

  expectNear(gibFromBytes(bytes_6_7_gib), 6.7, 0.001, "bytes convert to GiB, not MiB");
  expectNear(gibFromKib(kib_6_7_gib), 6.7, 0.001, "meminfo KiB converts to GiB, not MiB");

  expect(formatGib(bytes_6_7_gib, "0.1f") == "6.7", "6.7 GiB of bytes formats with one decimal");
  expect(formatGibFromKib(kib_6_7_gib, "0.1f") == "6.7",
         "6.7 GiB of memory KiB formats with one decimal");
  expect(formatGib(bytes_6_7_gib) == "6.7", "default precision stays one decimal");
  expect(formatGib(bytes_6_7_gib, "0.2f") == "6.70",
         "the template fixed-point precision is preserved");
  expect(formatGib(1073741824, "0.1f") == "1.0", "one GiB formats as 1.0");
  expect(formatGib(8589934592, "0.1f") == "8.0", "eight GiB formats as 8.0");

  expect(formatGib(bytes_6_7_gib, "0.1f") != "6860.7",
         "GiB conversion never renders the MiB value");
}

void testDisk() {
  const auto root = obar::readDiskStats("/");
  expect(root.has_value(), "root filesystem stats are available");
  if (root.has_value()) {
    expect(root->total_bytes > 0, "root total bytes are positive");
    expect(root->used_percent >= 0.0 && root->used_percent <= 100.0,
           "root used percent is in range");
    expect(root->free_bytes <= root->total_bytes, "free bytes do not exceed total");
  }

  expect(!obar::readDiskStats("/obar/definitely/missing").has_value(),
         "missing path has no disk stats");
}

} // namespace

int main() {
  testCpu();
  testMemory();
  testTemperature();
  testGibConversion();
  testDisk();

  if (failures != 0) {
    std::fprintf(stderr, "%d system stats test(s) failed\n", failures);
    return 1;
  }
  std::printf("system stats tests passed\n");
  return 0;
}
