# Live drivers

A `live` step's clients speak plain WebSockets and Phoenix channels on their own. For any other protocol, Proofstack runs a separate program, a driver, so that what the protocol needs stays out of Proofstack. There is one so far: `prooflive-livekit`, for calls on a LiveKit server.

## Install the LiveKit driver

```sh
go install github.com/JustinTurkaly/proofstack/adapters/livekit/prooflive-livekit@main
```

In place of `main`, use the commit of the Proofstack you run, so that the two agree. It is pure Go, with no C library, and needs Go 1.26 or later. Proofstack looks for it on PATH.

It needs a LiveKit server to call. For tests, run LiveKit's own [`livekit-server`](https://github.com/livekit/livekit/releases) on the same machine, with a key and secret made up for the run:

```sh
ip=$(hostname -I | cut -d' ' -f1) # on a Mac: ipconfig getifaddr en0
livekit-server --keys "callkey: $CALL_SECRET" --bind 127.0.0.1 --bind "$ip" --node-ip "$ip"
```

The secret has to be 32 characters or longer. Give the machine's own address as well as 127.0.0.1: in some sandboxes, a server on 127.0.0.1 alone makes a join slow, and now and then it never connects. The driver is tested with server 1.9.11. It works with LiveKit Cloud too, but every run then uses that account's minutes.

## The protocol, live-driver/v1

A driver is a program on PATH named `prooflive-` and the protocol's name. Proofstack starts one for a scenario when its first client of that protocol opens, and closes the driver's stdin when the scenario ends. The driver then ends its clients and exits within three seconds.

Both sides write one JSON document a line. The driver's stdout holds nothing else. What it writes to stderr is shown when it stops early.

The driver's first line says which version it speaks:

```json
{"driver": "live-driver/v1"}
```

Proofstack then writes requests to its stdin:

```json
{"id": 1, "do": "open", "client": "ana", "url": "ws://127.0.0.1:7880", "params": {"token": "..."}}
{"id": 2, "do": "send", "client": "ana", "topic": "lk.chat", "text": "hello"}
{"id": 3, "do": "send", "client": "ana", "topic": "orders", "json": {"cups": 2}}
{"id": 4, "do": "play", "client": "ana", "tone": 440, "ms": 1000}
{"id": 5, "do": "close", "client": "ana"}
```

`params` is the open's `query`. The driver answers each request once, with its `id`, when it is done. A `play` is done when the sound starts.

```json
{"id": 1}
{"id": 1, "refused": {"reason": "unauthorized"}}
{"id": 2, "error": "ben has made no sound to caption"}
```

`refused` is the server's no to an open, which a check may expect. `error` is anything else, and fails the step. Neither may quote a token or a key.

At any time, the driver says what a client noticed, or that its connection ended without being asked to:

```json
{"client": "ben", "event": "heard", "payload": {"who": "ana", "tone": 440, "level_db": -13}}
{"client": "ben", "ended": "room deleted"}
```

An event is a row of the live step with `dir` `in`, and its `topic` and `payload` as given.
