cmake_minimum_required(VERSION 3.20)

project(obar VERSION 0.1.0 LANGUAGES C CXX)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
set(CMAKE_CXX_STANDARD 23)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

find_package(PkgConfig REQUIRED)
pkg_check_modules(WAYLAND_CLIENT REQUIRED IMPORTED_TARGET wayland-client)
pkg_check_modules(WAYLAND_CURSOR REQUIRED IMPORTED_TARGET wayland-cursor)
pkg_check_modules(WAYLAND_EGL REQUIRED IMPORTED_TARGET wayland-egl)
pkg_check_modules(EGL REQUIRED IMPORTED_TARGET egl)
pkg_check_modules(GLESV2 REQUIRED IMPORTED_TARGET glesv2)
pkg_check_modules(FREETYPE REQUIRED IMPORTED_TARGET freetype2)
pkg_check_modules(HARFBUZZ REQUIRED IMPORTED_TARGET harfbuzz)
pkg_check_modules(FONTCONFIG REQUIRED IMPORTED_TARGET fontconfig)
pkg_check_modules(LIBSYSTEMD REQUIRED IMPORTED_TARGET libsystemd)
pkg_check_modules(LIBPULSE REQUIRED IMPORTED_TARGET libpulse)
pkg_check_modules(TOMLPLUSPLUS REQUIRED IMPORTED_TARGET tomlplusplus)
pkg_check_modules(LIBPNG REQUIRED IMPORTED_TARGET libpng)
pkg_check_modules(YYJSON IMPORTED_TARGET yyjson)

if(YYJSON_FOUND)
  set(YYJSON_TARGET PkgConfig::YYJSON)
else()
  find_path(YYJSON_INCLUDE_DIR NAMES yyjson.h)
  find_library(YYJSON_LIBRARY NAMES yyjson)
  if(NOT YYJSON_INCLUDE_DIR OR NOT YYJSON_LIBRARY)
    message(FATAL_ERROR "yyjson not found; enter the Nix dev shell")
  endif()
  add_library(yyjson_external UNKNOWN IMPORTED)
  set_target_properties(yyjson_external PROPERTIES
    IMPORTED_LOCATION "${YYJSON_LIBRARY}"
    INTERFACE_INCLUDE_DIRECTORIES "${YYJSON_INCLUDE_DIR}")
  set(YYJSON_TARGET yyjson_external)
endif()

find_program(WAYLAND_SCANNER NAMES wayland-scanner REQUIRED)

if(NOT DEFINED ENV{WLR_PROTOCOLS_DIR})
  message(FATAL_ERROR "WLR_PROTOCOLS_DIR is not set; enter the Nix dev shell")
endif()
if(NOT DEFINED ENV{WAYLAND_PROTOCOLS_DIR})
  message(FATAL_ERROR "WAYLAND_PROTOCOLS_DIR is not set; enter the Nix dev shell")
endif()

set(PROTOCOL_DIR "${CMAKE_BINARY_DIR}/protocols")
file(MAKE_DIRECTORY "${PROTOCOL_DIR}")
set(PROTOCOL_SOURCES)
set(PROTOCOL_HEADERS)

function(add_wayland_protocol xml base)
  set(header "${PROTOCOL_DIR}/${base}-client-protocol.h")
  set(code "${PROTOCOL_DIR}/${base}-protocol.c")

  add_custom_command(
    OUTPUT "${header}"
    COMMAND "${WAYLAND_SCANNER}" client-header "${xml}" "${header}"
    DEPENDS "${xml}"
    COMMENT "Generating ${base} client header"
    VERBATIM
  )
  add_custom_command(
    OUTPUT "${code}"
    COMMAND "${WAYLAND_SCANNER}" private-code "${xml}" "${code}"
    DEPENDS "${xml}"
    COMMENT "Generating ${base} private code"
    VERBATIM
  )

  set(PROTOCOL_SOURCES "${PROTOCOL_SOURCES}" "${code}" PARENT_SCOPE)
  set(PROTOCOL_HEADERS "${PROTOCOL_HEADERS}" "${header}" PARENT_SCOPE)
endfunction()

add_wayland_protocol(
  "$ENV{WLR_PROTOCOLS_DIR}/unstable/wlr-layer-shell-unstable-v1.xml"
  "wlr-layer-shell-unstable-v1"
)
add_wayland_protocol(
  "$ENV{WAYLAND_PROTOCOLS_DIR}/staging/fractional-scale/fractional-scale-v1.xml"
  "fractional-scale-v1"
)
add_wayland_protocol(
  "$ENV{WAYLAND_PROTOCOLS_DIR}/stable/viewporter/viewporter.xml"
  "viewporter"
)
# Reserved for later popup/tooltip surfaces; not used by the bar yet.
add_wayland_protocol(
  "$ENV{WAYLAND_PROTOCOLS_DIR}/stable/xdg-shell/xdg-shell.xml"
  "xdg-shell"
)

set(OBAR_SOURCES
  src/app/main.cpp
  src/app/application.cpp
  src/bar/bar.cpp
  src/bar/bar_layout.cpp
  src/config/config.cpp
  src/platform/wayland/layer_shell_protocol.c
  src/platform/wayland/wayland_backend.cpp
  src/render/egl_renderer.cpp
  src/render/image_renderer.cpp
  src/render/rect_renderer.cpp
  src/render/shader_program.cpp
  src/services/audio/volume_service.cpp
  src/services/audio/volume_state.cpp
  src/services/battery/battery_service.cpp
  src/services/battery/battery_state.cpp
  src/services/clock/clock_format.cpp
  src/services/clock/clock_service.cpp
  src/services/compositor/niri_backend.cpp
  src/services/compositor/niri_ipc.cpp
  src/services/compositor/niri_state.cpp
  src/services/compositor/sway_backend.cpp
  src/services/compositor/sway_ipc.cpp
  src/services/compositor/sway_workspace_parser.cpp
  src/services/compositor/workspace_actions.cpp
  src/services/mpris/mpris_service.cpp
  src/services/mpris/mpris_state.cpp
  src/services/network/network_service.cpp
  src/services/network/network_state.cpp
  src/services/system/cpu_stat.cpp
  src/services/system/disk_stats.cpp
  src/services/system/format_template.cpp
  src/services/system/gib_format.cpp
  src/services/system/memory_info.cpp
  src/services/system/system_monitor_service.cpp
  src/services/system/temp_sensor.cpp
  src/services/tray/tray_icon_theme.cpp
  src/services/tray/tray_service.cpp
  src/services/tray/tray_state.cpp
  src/text/font.cpp
  src/text/glyph_atlas.cpp
  src/text/text_renderer.cpp
  src/widgets/battery.cpp
  src/widgets/clock.cpp
  src/widgets/media.cpp
  src/widgets/network.cpp
  src/widgets/system.cpp
  src/widgets/tray.cpp
  src/widgets/volume.cpp
  src/widgets/workspace_filter.cpp
  src/widgets/workspaces.cpp
)

add_executable(obar ${OBAR_SOURCES} ${PROTOCOL_SOURCES} ${PROTOCOL_HEADERS})
target_include_directories(obar PRIVATE src "${PROTOCOL_DIR}")
target_link_libraries(obar PRIVATE
  PkgConfig::WAYLAND_CLIENT
  PkgConfig::WAYLAND_CURSOR
  PkgConfig::WAYLAND_EGL
  PkgConfig::EGL
  PkgConfig::GLESV2
  PkgConfig::FREETYPE
  PkgConfig::HARFBUZZ
  PkgConfig::FONTCONFIG
  PkgConfig::LIBSYSTEMD
  PkgConfig::LIBPULSE
  PkgConfig::TOMLPLUSPLUS
  PkgConfig::LIBPNG
  ${YYJSON_TARGET}
)
target_compile_options(obar PRIVATE -Wall -Wextra -Wpedantic)

install(TARGETS obar RUNTIME DESTINATION bin)

enable_testing()
add_test(NAME version COMMAND obar --version)
set_tests_properties(version PROPERTIES PASS_REGULAR_EXPRESSION "obar 0.1.0-dev")

add_executable(obar_sway_parser_tests
  tests/unit/sway_parser_test.cpp
  src/services/compositor/sway_workspace_parser.cpp
)
target_include_directories(obar_sway_parser_tests PRIVATE src)
target_link_libraries(obar_sway_parser_tests PRIVATE ${YYJSON_TARGET})
target_compile_options(obar_sway_parser_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME sway_parser COMMAND obar_sway_parser_tests)

add_executable(obar_sway_ipc_tests
  tests/unit/sway_ipc_test.cpp
  src/services/compositor/sway_ipc.cpp
)
target_include_directories(obar_sway_ipc_tests PRIVATE src)
target_compile_options(obar_sway_ipc_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME sway_ipc COMMAND obar_sway_ipc_tests)

add_executable(obar_network_tests
  tests/unit/network_format_test.cpp
  src/services/network/network_state.cpp
)
target_include_directories(obar_network_tests PRIVATE src)
target_compile_options(obar_network_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME network_format COMMAND obar_network_tests)

add_executable(obar_config_tests
  tests/unit/config_test.cpp
  src/config/config.cpp
  src/services/system/format_template.cpp
)
target_include_directories(obar_config_tests PRIVATE src)
target_compile_definitions(obar_config_tests PRIVATE OBAR_SOURCE_DIR="${CMAKE_SOURCE_DIR}")
target_link_libraries(obar_config_tests PRIVATE PkgConfig::TOMLPLUSPLUS)
target_compile_options(obar_config_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME config COMMAND obar_config_tests)

add_executable(obar_volume_format_tests
  tests/unit/volume_format_test.cpp
  src/services/audio/volume_state.cpp
)
target_include_directories(obar_volume_format_tests PRIVATE src)
target_compile_options(obar_volume_format_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME volume_format COMMAND obar_volume_format_tests)

add_executable(obar_battery_format_tests
  tests/unit/battery_format_test.cpp
  src/services/battery/battery_state.cpp
  src/services/system/format_template.cpp
)
target_include_directories(obar_battery_format_tests PRIVATE src)
target_compile_options(obar_battery_format_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME battery_format COMMAND obar_battery_format_tests)

add_executable(obar_clock_format_tests
  tests/unit/clock_format_test.cpp
  src/services/clock/clock_format.cpp
)
target_include_directories(obar_clock_format_tests PRIVATE src)
target_compile_options(obar_clock_format_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME clock_format COMMAND obar_clock_format_tests)

add_executable(obar_media_format_tests
  tests/unit/media_format_test.cpp
  src/services/mpris/mpris_state.cpp
  src/services/system/format_template.cpp
)
target_include_directories(obar_media_format_tests PRIVATE src)
target_compile_options(obar_media_format_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME media_format COMMAND obar_media_format_tests)

add_executable(obar_tray_icon_tests
  tests/unit/tray_icon_test.cpp
  src/services/tray/tray_state.cpp
)
target_include_directories(obar_tray_icon_tests PRIVATE src)
target_compile_options(obar_tray_icon_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME tray_icon COMMAND obar_tray_icon_tests)

add_executable(obar_tray_icon_theme_tests
  tests/unit/tray_icon_theme_test.cpp
  src/services/tray/tray_icon_theme.cpp
  src/services/tray/tray_state.cpp
)
target_include_directories(obar_tray_icon_theme_tests PRIVATE src)
target_link_libraries(obar_tray_icon_theme_tests PRIVATE PkgConfig::LIBPNG)
target_compile_options(obar_tray_icon_theme_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME tray_icon_theme COMMAND obar_tray_icon_theme_tests)

add_executable(obar_workspace_actions_tests
  tests/unit/workspace_actions_test.cpp
  src/services/compositor/workspace_actions.cpp
)
target_include_directories(obar_workspace_actions_tests PRIVATE src)
target_compile_options(obar_workspace_actions_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME workspace_actions COMMAND obar_workspace_actions_tests)

add_executable(obar_workspace_layout_tests
  tests/unit/workspace_layout_test.cpp
)
target_include_directories(obar_workspace_layout_tests PRIVATE src)
target_compile_options(obar_workspace_layout_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME workspace_layout COMMAND obar_workspace_layout_tests)

add_executable(obar_workspace_filter_tests
  tests/unit/workspace_filter_test.cpp
  src/widgets/workspace_filter.cpp
)
target_include_directories(obar_workspace_filter_tests PRIVATE src)
target_compile_options(obar_workspace_filter_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME workspace_filter COMMAND obar_workspace_filter_tests)

add_executable(obar_niri_state_tests
  tests/unit/niri_state_test.cpp
  src/services/compositor/niri_state.cpp
  src/services/compositor/niri_ipc.cpp
)
target_include_directories(obar_niri_state_tests PRIVATE src)
target_link_libraries(obar_niri_state_tests PRIVATE ${YYJSON_TARGET})
target_compile_options(obar_niri_state_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME niri_state COMMAND obar_niri_state_tests)

add_executable(obar_format_template_tests
  tests/unit/format_template_test.cpp
  src/services/system/format_template.cpp
)
target_include_directories(obar_format_template_tests PRIVATE src)
target_compile_options(obar_format_template_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME format_template COMMAND obar_format_template_tests)

add_executable(obar_system_stats_tests
  tests/unit/system_stats_test.cpp
  src/services/system/cpu_stat.cpp
  src/services/system/disk_stats.cpp
  src/services/system/format_template.cpp
  src/services/system/gib_format.cpp
  src/services/system/memory_info.cpp
  src/services/system/system_monitor_service.cpp
  src/services/system/temp_sensor.cpp
)
target_include_directories(obar_system_stats_tests PRIVATE src)
target_compile_options(obar_system_stats_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME system_stats COMMAND obar_system_stats_tests)

add_executable(obar_font_weight_tests
  tests/unit/font_weight_test.cpp
  src/text/font.cpp
)
target_include_directories(obar_font_weight_tests PRIVATE src)
target_link_libraries(obar_font_weight_tests PRIVATE
  PkgConfig::FREETYPE
  PkgConfig::HARFBUZZ
  PkgConfig::FONTCONFIG
)
target_compile_options(obar_font_weight_tests PRIVATE -Wall -Wextra -Wpedantic)
add_test(NAME font_weight COMMAND obar_font_weight_tests)
