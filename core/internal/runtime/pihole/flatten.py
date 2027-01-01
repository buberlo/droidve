"""Materialize GCC and binutils hard links after Alpine signature verification."""
import copy
import hashlib
from pathlib import Path
import tarfile

manifest = {}
for line in Path("packages.sha256").read_text().splitlines():
    digest, filename = line.split()
    manifest[filename] = digest

for package in ("binutils", "gcc"):
    source, = Path("packages").glob(package + "-*.apk")
    if hashlib.sha256(source.read_bytes()).hexdigest() != manifest[str(source)]:
        raise ValueError(f"Unexpected package contents: {source}")
    with tarfile.open(source, ignore_zeros=True) as src, tarfile.open(
        package + ".tgz", "w:gz", compresslevel=1
    ) as dest:
        for entry in src:
            if entry.name.startswith("."):
                continue
            path = Path(entry.name)
            if path.parts[0] not in ("usr", "lib", "bin") or ".." in path.parts:
                raise ValueError(entry.name)
            origin = src.getmember(entry.linkname) if entry.islnk() else entry
            item = copy.copy(origin)
            item.name = entry.name
            dest.addfile(item, src.extractfile(origin) if origin.isfile() else None)
