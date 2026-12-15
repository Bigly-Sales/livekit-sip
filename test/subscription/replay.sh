#!/bin/bash
# Run from a temporary staging directory alongside lkprobe and the candidate binary.
set -euo pipefail
[[ $(hostname) == vmss-staging-livekit-sip-* && $EUID != 0 ]]
export PARENT_NET=$(readlink /proc/self/ns/net)
sudo -n unshare --net --pid --fork --kill-child --mount-proc bash -se -- "$PARENT_NET" "$1" "${2:-active}" <<'LAB'
[[ $(readlink /proc/self/ns/net) != "$1" ]] || exit 1
ip link set lo up
ip link add dummy0 type dummy
ip addr add 192.0.2.1/24 dev dummy0
ip link set dummy0 up
sysctl net.ipv4.tcp_retries2
run() { runuser -u "$SUDO_USER" -- env GOMAXPROCS=2 "$@"; }
run redis-server --bind 127.0.0.1 --port 16379 --save '' --appendonly no >redis.log 2>&1 &
run livekit-server --dev --node-ip 192.0.2.1 --port 17880 >server.log 2>&1 &
sleep 2
run "$2" --config-body 'redis:
  address: 127.0.0.1:16379
api_key: devkey
api_secret: secret
ws_url: ws://127.0.0.1:17880
cluster_id: lab
sip_port: 15060
local_net: 192.0.2.0/24
rtp_port: 20000-20100
' >worker.log 2>&1 &
sleep 3
python3 -u replay.py "$3"
LAB
