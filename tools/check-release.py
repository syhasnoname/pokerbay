"""Validate binary headers, archive contents and both image descriptors."""
import gzip
import hashlib
import io
import json
from pathlib import Path
import sys
import tarfile

root = Path(sys.argv[1])
for system in ("linux", "windows", "darwin"):
    for i, arch in enumerate(("amd64", "arm64")):
        name = f"pokerbay-{system}-{arch}" + (".exe" if system == "windows" else "")
        raw = (root / name).read_bytes()
        assert len(raw) <= 50_000_000
        if system == "windows":
            pe = int.from_bytes(raw[60:64], "little")
            assert raw[pe:pe+4] == b"PE\0\0"
            assert int.from_bytes(raw[pe+4:pe+6], "little") == [0x8664, 0xaa64][i]
        elif system == "darwin":
            assert raw[:4] == bytes.fromhex("cffaedfe")
            assert int.from_bytes(raw[4:8], "little") == [0x1000007, 0x100000c][i]
        else:
            assert raw[:4] == b"\x7fELF"
            assert int.from_bytes(raw[18:20], "little") == [62, 183][i]
        print(name, len(raw))

def digest(b):
    return "sha256:" + hashlib.sha256(b).hexdigest()

def load(ref):
    b = archive.extractfile("blobs/" + ref["digest"].replace(":", "/")).read()
    assert digest(b) == ref["digest"] and len(b) == ref["size"]
    return b

with tarfile.open(root / "pokerbay-oci.tar") as archive:
    refs = json.load(archive.extractfile("index.json"))["manifests"]
    platforms = json.loads(load(refs[0]))["manifests"]
    assert {r["platform"]["architecture"] for r in platforms} == {"amd64","arm64"}
    for ref in platforms:
        image = json.loads(load(ref))
        cfg = json.loads(load(image["config"]))
        arch = ref["platform"]["architecture"]
        assert cfg["os"] == "linux" and cfg["architecture"] == arch
        assert cfg["config"]["Entrypoint"] == ["/pokerbay","--supervise"]
        layer = gzip.decompress(load(image["layers"][0]))
        assert cfg["rootfs"]["diff_ids"] == [digest(layer)]
        with tarfile.open(fileobj=io.BytesIO(layer)) as files:
            assert files.getnames() == ["pokerbay"]
            assert files.extractfile("pokerbay").read() == (root / ("pokerbay-linux-" + arch)).read_bytes()
        print("OCI", arch, "OK")
