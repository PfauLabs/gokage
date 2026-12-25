"""Checks what running the release archives would not show.

    check-archives.py <directory> <path of the build machine> ...

No file may contain one of the paths. The darwin/arm64 binary must have an intact ad-hoc
signature, because Apple Silicon kills a program without one, and no macOS runner tests it.
"""

import hashlib
import pathlib
import struct
import sys
import tarfile
import zipfile

LC_CODE_SIGNATURE = 0x1D
CODE_DIRECTORY = 0xFADE0C02
CS_ADHOC = 0x2


def files(archive: pathlib.Path) -> dict[str, bytes]:
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as z:
            return {i.filename: z.read(i) for i in z.infolist() if not i.is_dir()}
    with tarfile.open(archive) as t:
        return {m.name: t.extractfile(m).read() for m in t if m.isfile()}


def signature_error(binary: bytes) -> str | None:
    commands = struct.unpack_from("<I", binary, 16)[0]
    at = 32
    for _ in range(commands):
        command, size, start = struct.unpack_from("<III", binary, at)
        if command == LC_CODE_SIGNATURE:
            break
        at += size
    else:
        return "no LC_CODE_SIGNATURE"

    # The signature is a big-endian list of blobs; the code directory is the first one.
    directory = start + struct.unpack_from(">I", binary, start + 16)[0]
    magic, _, _, flags, hashes, _, _, slots, limit = struct.unpack_from(">9I", binary, directory)
    if magic != CODE_DIRECTORY:
        return "no code directory"
    if not flags & CS_ADHOC:
        return "the signature is not ad hoc"
    if limit != start:
        return "the signature does not cover the whole program"
    page = 1 << binary[directory + 39]
    for slot in range(slots):
        want = binary[directory + hashes + 32 * slot :][:32]
        if hashlib.sha256(binary[slot * page : min((slot + 1) * page, limit)]).digest() != want:
            return f"the hash of page {slot} is wrong"
    return None


def main() -> None:
    directory, *paths = sys.argv[1:]
    errors = []
    signed = 0
    for archive in sorted(pathlib.Path(directory).glob("gokage-*")):
        for name, content in files(archive).items():
            errors += [f"{archive.name}: {name} contains {p}" for p in paths if f"{p}/".encode() in content]
            if archive.name.endswith("-darwin-arm64.tar.gz") and name.endswith("/gokage"):
                signed += 1
                if error := signature_error(content):
                    errors.append(f"{archive.name}: {error}")
    if signed != 1:
        errors.append(f"found {signed} darwin/arm64 binaries instead of one")
    if errors:
        sys.exit("\n".join(errors))
    print("The archives hold no local paths, and the darwin/arm64 binary is signed ad hoc.")


if __name__ == "__main__":
    main()
