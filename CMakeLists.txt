cmake_minimum_required(VERSION 3.20)

project(obar VERSION 0.1.0 LANGUAGES C CXX)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
set(CMAKE_CXX_STANDARD 23)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

find_package(PkgConfig REQUIRED)
pkg_check_modules(WAYLAND_CLIENT REQUIRED IMPORTED_TARGET wayland-client)
pkg_check_modules(WAYLAND_EGL REQUIRED IMPORTED_TARGET wayland-egl)
pkg_check_modules(EGL REQUIRED IMPORTED_TARGET egl)
pkg_check_modules(GLESV2 REQUIRED IMPORTED_TARGET glesv2)
pkg_check_modules(FREETYPE REQUIRED IMPORTED_TARGET freetype2)
pkg_check_modules(HARFBUZZ REQUIRED IMPORTED_TARGET harfbuzz)
pkg_check_modules(FONTCONFIG REQUIRED IMPORTED_TARGET fontconfig)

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
  src/platform/wayland/layer_shell_protocol.c
  src/platform/wayland/wayland_backend.cpp
  src/render/egl_renderer.cpp
  src/render/shader_program.cpp
  src/text/font.cpp
  src/text/glyph_atlas.cpp
  src/text/text_renderer.cpp
)

add_executable(obar ${OBAR_SOURCES} ${PROTOCOL_SOURCES} ${PROTOCOL_HEADERS})
target_include_directories(obar PRIVATE src "${PROTOCOL_DIR}")
target_link_libraries(obar PRIVATE
  PkgConfig::WAYLAND_CLIENT
  PkgConfig::WAYLAND_EGL
  PkgConfig::EGL
  PkgConfig::GLESV2
  PkgConfig::FREETYPE
  PkgConfig::HARFBUZZ
  PkgConfig::FONTCONFIG
)
target_compile_options(obar PRIVATE -Wall -Wextra -Wpedantic)

install(TARGETS obar RUNTIME DESTINATION bin)

enable_testing()
add_test(NAME version COMMAND obar --version)
set_tests_properties(version PROPERTIES PASS_REGULAR_EXPRESSION "obar 0.1.0-dev")
