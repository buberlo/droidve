cmake_minimum_required(VERSION 3.20)
project(droidve_runtime LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

set(handler_sources src/dispatch.cpp src/path.cpp src/fakeroot.cpp
    src/sysvshm.cpp src/elf_loader.cpp)
add_executable(droidve-runtime src/main.cpp src/seccomp.cpp ${handler_sources})
# SIGSYS runs with guest TLS and may run after a guest execve.
set_source_files_properties(${handler_sources} PROPERTIES COMPILE_OPTIONS
    "-fno-builtin;-fno-stack-protector;-fno-exceptions;-fno-rtti;-fno-asynchronous-unwind-tables")
target_compile_options(droidve-runtime PRIVATE -Wall -Wextra -Wno-unused-parameter
    -Wno-missing-field-initializers -fno-rtti -fno-exceptions)
target_link_options(droidve-runtime PRIVATE -Wl,-z,noexecstack)

add_executable(droidve-extract setup/main.cpp setup/third_party/zstddeclib.c)
target_include_directories(droidve-extract PRIVATE setup setup/third_party)
target_compile_options(droidve-extract PRIVATE -Wall -Wextra -Wno-unused-parameter
    $<$<COMPILE_LANGUAGE:CXX>:-fno-rtti;-fno-exceptions>)
set_source_files_properties(setup/third_party/zstddeclib.c PROPERTIES
    COMPILE_OPTIONS "-Wno-unused-function;-Wno-sign-compare")
target_link_libraries(droidve-extract PRIVATE z)

if(ANDROID)
    target_link_options(droidve-runtime PRIVATE -static -nostdlib++ -Wl,--image-base=0x1F00000000)
    target_link_options(droidve-extract PRIVATE -static-libstdc++)
else()
    target_compile_options(droidve-runtime PRIVATE -fPIE)
    target_link_options(droidve-runtime PRIVATE -pie -Wl,-z,now)
endif()
