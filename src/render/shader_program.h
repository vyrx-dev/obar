#pragma once

#include <GLES3/gl3.h>

namespace obar {

class ShaderProgram {
public:
  ShaderProgram() = default;
  ~ShaderProgram();

  ShaderProgram(const ShaderProgram&) = delete;
  ShaderProgram& operator=(const ShaderProgram&) = delete;

  bool build(const char* vertex_source, const char* fragment_source);
  void destroy();
  void use() const;

  [[nodiscard]] GLint uniformLocation(const char* name) const;
  [[nodiscard]] bool valid() const {
    return program_ != 0;
  }

private:
  GLuint program_ = 0;
};

} // namespace obar
