"""Packs square PNGs into a Windows .ico, newest-format (PNG) frames only.

Windows Vista and later read PNG-compressed icon frames at every size, which is
what the existing Warden.ico already used. Called by scripts/render-icons.sh.
"""

import struct
import sys


def png_size(data):
    if data[:8] != b"\x89PNG\r\n\x1a\n" or data[12:16] != b"IHDR":
        raise SystemExit("not a PNG: expected an 8-byte signature and an IHDR chunk")
    width, height = struct.unpack(">II", data[16:24])
    if width != height:
        raise SystemExit("icon frames must be square, got %dx%d" % (width, height))
    if not 1 <= width <= 256:
        raise SystemExit("icon frames must be 1..256 pixels, got %d" % width)
    return width


def main(argv):
    if len(argv) < 3:
        raise SystemExit("usage: write-ico.py OUTPUT.ico FRAME.png [FRAME.png ...]")
    out, sources = argv[1], argv[2:]
    frames = []
    for path in sources:
        with open(path, "rb") as f:
            data = f.read()
        frames.append((png_size(data), data))
    frames.sort(key=lambda frame: frame[0])
    if len({size for size, _ in frames}) != len(frames):
        raise SystemExit("two frames have the same size")

    header = struct.pack("<HHH", 0, 1, len(frames))
    offset = len(header) + 16 * len(frames)
    directory, payload = b"", b""
    for size, data in frames:
        # 256 is stored as 0; colour count and planes stay 0 for PNG frames.
        directory += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32,
                                 len(data), offset)
        payload += data
        offset += len(data)
    with open(out, "wb") as f:
        f.write(header + directory + payload)
    print("%s: %d frames (%s)" % (out, len(frames), ", ".join(str(s) for s, _ in frames)))


if __name__ == "__main__":
    main(sys.argv)
