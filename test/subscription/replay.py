"""Exercise the real participant RPC without connecting to a carrier."""
import os
import re
import socket
import subprocess
import sys
import time


def subscribers():
    raw = subprocess.check_output(
        ["redis-cli", "-p", "16379", "client", "list", "type", "pubsub"], text=True
    )
    clients = [dict(field.split("=", 1) for field in line.split()) for line in raw.splitlines() if line]
    return {c["addr"].split(":")[-1] for c in clients if int(c["sub"]) > 0}


def call_id(packet):
    return re.search(rb"(?im)^call-id: *([^\r\n]+)", packet)[1]


def tc(*args):
    subprocess.run(["tc", *args], check=True)


def request():
    result = subprocess.run(["runuser", "-u", os.environ["SUDO_USER"], "--", "./lkprobe"],
                            timeout=6, capture_output=True, text=True)
    print(result.stdout.strip(), result.stderr[-200:])
    if result.returncode and "no response from servers" not in result.stdout:
        raise RuntimeError("unexpected probe error")
    return result.returncode == 0


if {name for _, name in socket.if_nameindex()} != {"lo", "dummy0"}:
    raise RuntimeError("expected private network")
sink = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
sink.bind(("127.0.0.1", 15061))
sink.settimeout(3)
before_idle, = subscribers()
time.sleep(12)
if subscribers() != {before_idle}:
    raise RuntimeError("healthy idle subscription churned")
print("healthy idle subscription stable for 12s")
if not request():
    raise RuntimeError("baseline RPC failed")
invite = sink.recv(65535)
if not invite.startswith(b"INVITE "):
    raise RuntimeError("missing baseline INVITE")
time.sleep(1)
old, = subscribers()
tc("qdisc", "add", "dev", "lo", "root", "handle", "1:", "prio")
tc("qdisc", "add", "dev", "lo", "parent", "1:3", "handle", "30:", "netem", "loss", "100%")
start = time.monotonic()
for field in ("sport", "dport"):
    tc("filter", "add", "dev", "lo", "protocol", "ip", "parent", "1:", "prio",
       "1", "u32", "match", "ip", field, old, "0xffff", "flowid", "1:3")
idle = sys.argv[1] == "idle"
if idle:
    # No new RPCs until the worker has independently re-subscribed.
    while not subscribers() - {old}:
        if time.monotonic() - start > 30:
            raise RuntimeError("idle subscription did not reconnect")
        time.sleep(.2)
    print(f"replacement subscription at {time.monotonic()-start:.2f}s")
failed = False
while time.monotonic() - start < 30:
    ok = request()
    elapsed = time.monotonic() - start
    print(f"elapsed={elapsed:.2f}s")
    if ok:
        if (not idle and not failed) or elapsed > 30:
            raise RuntimeError("invalid fault or late recovery")
        if not subscribers() - {old}:
            raise RuntimeError("no replacement subscription")
        while time.monotonic() - start < 33:
            packet = sink.recv(65535)
            if packet.startswith(b"INVITE ") and call_id(packet) != call_id(invite):
                break
        else:
            raise RuntimeError("no new INVITE")
        print("recovered with new INVITE")
        break
    failed = True
    time.sleep(.5)
else:
    raise RuntimeError("no recovery in 30 seconds")
