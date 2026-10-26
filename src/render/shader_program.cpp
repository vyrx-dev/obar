#include "render/shader_program.h"

#include <cstdio>
#include <string>
#include <vector>

namespace obar {

namespace {

GLuint compileShader(GLenum type, const char* source) {
  const GLuint shader = glCreateShader(type);
  if (shader == 0) {
    std::fprintf(stderr, "obar: glCreateShader failed\n");
    return 0;
  }

  glShaderSource(shader, 1, &source, nullptr);
  glCompileShader(shader);

  GLint compiled = GL_FALSE;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &compiled);
  if (compiled == GL_TRUE) {
    return shader;
  }

  GLint log_length = 0;
  glGetShaderiv(shader, GL_INFO_LOG_LENGTH, &log_length);
  std::vector<char> log(static_cast<std::size_t>(log_length > 1 ? log_length : 1), '\0');
  glGetShaderInfoLog(shader, log_length, nullptr, log.data());
  std::fprintf(stderr, "obar: shader compile failed: %s\n", log.data());
  glDeleteShader(shader);
  return 0;
}

} // namespace

ShaderProgram::~ShaderProgram() {
  destroy();
}

bool ShaderProgram::build(const char* vertex_source, const char* fragment_source) {
  destroy();

  const GLuint vertex_shader = compileShader(GL_VERTEX_SHADER, vertex_source);
  if (vertex_shader == 0) {
    return false;
  }
  const GLuint fragment_shader = compileShader(GL_FRAGMENT_SHADER, fragment_source);
  if (fragment_shader == 0) {
    glDeleteShader(vertex_shader);
    return false;
  }

  const GLuint program = glCreateProgram();
  if (program == 0) {
    std::fprintf(stderr, "obar: glCreateProgram failed\n");
    glDeleteShader(vertex_shader);
    glDeleteShader(fragment_shader);
    return false;
  }

  glAttachShader(program, vertex_shader);
  glAttachShader(program, fragment_shader);
  glLinkProgram(program);
  glDeleteShader(vertex_shader);
  glDeleteShader(fragment_shader);

  GLint linked = GL_FALSE;
  glGetProgramiv(program, GL_LINK_STATUS, &linked);
  if (linked != GL_TRUE) {
    GLint log_length = 0;
    glGetProgramiv(program, GL_INFO_LOG_LENGTH, &log_length);
    std::vector<char> log(static_cast<std::size_t>(log_length > 1 ? log_length : 1), '\0');
    glGetProgramInfoLog(program, log_length, nullptr, log.data());
    std::fprintf(stderr, "obar: shader link failed: %s\n", log.data());
    glDeleteProgram(program);
    return false;
  }

  program_ = program;
  return true;
}

void ShaderProgram::destroy() {
  if (program_ != 0) {
    glDeleteProgram(program_);
    program_ = 0;
  }
}

void ShaderProgram::use() const {
  glUseProgram(program_);
}

GLint ShaderProgram::uniformLocation(const char* name) const {
  return glGetUniformLocation(program_, name);
}

} // namespace obar
