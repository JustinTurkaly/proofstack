#!/usr/bin/env bash
# Starts what the plan needs on this machine: LiveKit's server, of the
# version the driver is tested with, and the driver on PATH. Run it from the
# repo's top folder on Linux; its argument is a folder on PATH for both.
# PROOFSTACK_VAR_call_secret is the key to make up for the server.
set -euo pipefail
bin=${1:?usage: examples/call-steps/start.sh FOLDER_ON_PATH}
version=1.9.11
sum=9aec26a7a3a2ece916711792070b4db1eeb39ec3b3914e84b0b4f0e5d4d70d6d # from the release's checksums.txt, linux amd64

mkdir -p "$bin"
if ! command -v livekit-server > /dev/null; then
  got=$(mktemp -d)
  curl -fsSL --retry 3 -o "$got/server.tar.gz" "https://github.com/livekit/livekit/releases/download/v$version/livekit_${version}_linux_amd64.tar.gz"
  echo "$sum  $got/server.tar.gz" | sha256sum --check --quiet
  tar -xzf "$got/server.tar.gz" -C "$bin" livekit-server
fi
go build -C adapters/livekit -o "$(realpath "$bin")/prooflive-livekit" ./prooflive-livekit

# Sound goes over the machine's own address, not 127.0.0.1: callers send from
# the first, and on some machines (gVisor sandboxes are one) an answer from
# the second then looks like a stranger's, so a join takes a second longer
# and now and then never connects.
ip=$(hostname -I | cut -d' ' -f1)
livekit-server --keys "callkey: $PROOFSTACK_VAR_call_secret" --bind 127.0.0.1 --bind "$ip" --node-ip "$ip" > /tmp/livekit.log 2>&1 &
for _ in $(seq 1 50); do
  curl -sf -o /dev/null http://127.0.0.1:7880 && exit 0
  sleep 0.2
done
echo "livekit-server didn't start:"
cat /tmp/livekit.log
exit 1
