"""Build a two-platform, scratch-based OCI image archive without a registry."""
import gzip
import hashlib
import io
import json
from pathlib import Path
import sys
import tarfile

root = Path(sys.argv[1])
media = "application/vnd.oci.image."
tag = "pokerbay:local-rc"
def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()

def encode(obj):
    return json.dumps(obj, separators=(",", ":")).encode()

def put(archive, name, data, mode=0o644):
    header = tarfile.TarInfo(name)
    header.mode = mode
    header.size = len(data)
    archive.addfile(header, io.BytesIO(data))

def blob(kind, data):
    name = digest(data)
    put(output, "blobs/" + name.replace(":", "/"), data)
    return {"digest": name, "mediaType": media + kind, "size": len(data)}

with tarfile.open(root / "pokerbay-oci.tar", "w") as output:
    manifests = []
    for arch in ["amd64", "arm64"]:
        exe = (root / ("pokerbay-linux-" + arch)).read_bytes()
        assert exe[:4] == b"\x7fELF" and int.from_bytes(exe[18:20], "little") == {"amd64":62, "arm64":183}[arch]
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w") as layer:
            put(layer, "pokerbay", exe, 0o755)
        raw = buf.getvalue()
        compressed = blob("layer.v1.tar+gzip", gzip.compress(raw, mtime=0))
        platform = {"os":"linux", "architecture":arch}
        config = blob("config.v1+json", encode({
            **platform, "rootfs":{"type":"layers","diff_ids":[digest(raw)]},
            "config":{"Entrypoint":["/pokerbay","--supervise"],"Cmd":["--mode","persistent"],
                      "Volumes":{"/data":{}}, "ExposedPorts":{"8080/tcp":{}}}}))
        manifest = blob("manifest.v1+json", encode({
            "schemaVersion":2,"mediaType":media+"manifest.v1+json","config":config,"layers":[compressed]}))
        manifests.append({**manifest, "platform":platform})
    index = blob("index.v1+json", encode({"schemaVersion":2, "mediaType":media+"index.v1+json","manifests":manifests}))
    index["annotations"] = {"org.opencontainers.image.ref.name":tag,"io.containerd.image.name":"docker.io/library/"+tag}
    put(output, "oci-layout", encode({"imageLayoutVersion":"1.0.0"}))
    put(output, "index.json", encode({"schemaVersion":2,"mediaType":media+"index.v1+json","manifests":[index]}))
