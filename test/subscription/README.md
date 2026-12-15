# LiveKit SIP subscription recovery replay

[CU-1k5eh57cz4m](https://app.clickup.com/t/8511542/1k5eh57cz4m) targets recovery within 30 seconds after silent packet loss on an existing Redis subscription.

## Scope

Use the Azure staging SIP VM only. From a private temporary directory run the scripts as the staging operator with sudo access. Review the scripts first. They use root for namespace isolation and traffic control. The test launches unprivileged Redis, LiveKit Server in developer mode and a separate candidate SIP worker. The private network has loopback and a dummy interface with no external route. No live trunk, service configuration or real subscriber is used. Exiting the private PID namespace ends the test processes. Remove the temporary files after collecting sanitized results.

Build on Linux amd64 with the normal SIP native dependencies and Go toolchain. Copy both binaries, replay.sh and replay.py to the temporary directory. The host also needs Python 3, iproute2, util-linux, Redis CLI and server, and livekit-server.

```sh
go build -o candidate ./cmd/livekit-sip
go build -o lkprobe ./test/subscription
```

On staging run each command separately. For an unpatched negative control, pass the path of the installed staging binary instead of the candidate. A control timeout exits nonzero.

```sh
bash replay.sh ./candidate active
bash replay.sh ./candidate idle
```

The probe uses the generated SIPInternal client, validates the returned call and participant identity and checks a loopback INVITE with a new Call-ID. It does not wait for answer or exercise media or PSTN delivery. The worker stays running throughout each replay. New Redis connections are allowed. The original subscription port remains blocked in both directions. The timer starts before the filters are installed.

- Active mode requires an initial failed request, then issues fresh requests with distinct IDs. The first successful response must arrive within 30 seconds.
- Idle mode waits for a new subscribed Redis connection before sending another RPC. This tests recovery without incoming dial demand.
- A healthy connection must also survive a 12-second quiet interval without replacement. Inspect worker.log for the read timeout and stable worker identity. A service-wide Redis outage or denied new connections can exceed the target.

## Implementation boundaries

The single-address client sends PING every three seconds on the same subscription read by PSRPC. Any incoming reply refreshes the ten-second read bound. On socket timeout go-redis v9.14.0 discards the connection and replays its subscriptions. This relies on PSRPC v0.7.1 using one PubSub and ReceiveMessage. Repeat the replay after dependency changes. Cluster and ring clients retain upstream behavior. Missed requests are not replayed. Validate call outcomes before retrying.

## Staging measurements · 15 December 2026

Azure staging VM, isolated Redis, LiveKit Server 1.9.10, unchanged tcp_retries2 of 15. Times are seconds from fault injection to the first verified successful CreateSIPParticipant response.

| Worker source | Active | Idle |
| --- | --- | --- |
| Installed staging control | No recovery in 30 s | Not measured |
| c4327670 with heartbeat | 11.32 | 10.25 |
| 939c6e78 with heartbeat | 12.83 and 12.84 | 10.26 |

Both idle replays saw the replacement subscription at 8.02 s. The initial control and first production-source active run preceded the extra healthy-idle check. Each patched run returned a participant ID and produced a new INVITE without restarting the worker. These observations cover a single lost subscriber with Redis still reachable. They do not guarantee recovery during wider failures.
