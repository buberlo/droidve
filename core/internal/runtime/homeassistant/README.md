# Home Assistant ARM64 Python dependency

The pinned Home Assistant 2026.12.4 image requires PyCA cryptography 50.0.2.
Both published aarch64 musllinux wheels tested on the Astra terminated on
import. This wheel uses the same unmodified Python and Rust sources and the
guest's shared OpenSSL 3 library. It is specific to the ARM64 Alpine guest.
Keep the upstream OCI manifest digest pinned alongside this package.

## Build record

* Source [cryptography 50.0.2](https://pypi.org/project/cryptography/50.0.2/#files),
  source archive SHA-256 `7b46165bb56eb4704e2eaaf86f3c940d19154535d9b0ca7d6d590b04060e00d5`.
* Builder REDMAGIC Astra, Alpine 3.24.3, Python 3.14.10, Rust 1.96.1,
  Cargo 1.96.1, GCC 15.2.0, maturin 1.14.1. OpenSSL headers 3.5.10,
  runtime OpenSSL 3.5.9. Only the builder used the thread-stack option.
* The 32 external crates were verified against the included Cargo.lock.
  Their license files are in dependency-licenses.zip. The wheel contains
  the PyCA licenses, package metadata and a CycloneDX component list.
* Output SHA-256 `7c4868dfa4279fc35906234b48f5651dd291517efc51c9f94ee66b3542d12022`.
  Compiler paths and versions can affect the digest.

## Rebuild on an ARM64 Alpine builder

Extract the verified source archive. Install matching build tools, Python
headers, musl development files, libffi and OpenSSL development packages.
In the source directory, vendor the locked dependencies and build offline
using the normal upstream backend. On a disconnected builder transfer the
vendor tree and Cargo configuration from a staging machine.

```sh
mkdir -p .cargo
cargo vendor --locked --manifest-path src/rust/Cargo.toml vendor > .cargo/config.toml
export CARGO_BUILD_JOBS=2 CARGO_PROFILE_RELEASE_DEBUG=0
export CARGO_PROFILE_RELEASE_LTO=false CARGO_PROFILE_RELEASE_OPT_LEVEL=2
export OPENSSL_DIR=/usr OPENSSL_INCLUDE_DIR=/usr/include OPENSSL_LIB_DIR=/usr/lib
maturin build --offline --locked --release --interpreter /usr/local/bin/python3 --compatibility linux
```

Check the output wheel against the pinned guest in isolation before updating
the embedded file, digest, dependency notices and tests. The installer writes
only to a new /opt/ha-python tree. No system Python files are replaced.
