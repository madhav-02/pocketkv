# pocketkv

[![ci](https://github.com/madhav-02/pocketkv/actions/workflows/ci.yml/badge.svg)](https://github.com/madhav-02/pocketkv/actions/workflows/ci.yml)

A small Redis-compatible in-memory store in Go, built on raw TCP sockets with only the standard library. It speaks the Redis protocol, so `redis-cli` works with it. Keys can expire, and data survives a crash.

I built it to learn how Redis works inside. It's not a replacement for Redis.

## Run it

You need Go 1.27.5 or newer.

```
git clone https://github.com/madhav-02/pocketkv.git
cd pocketkv
make build
./bin/pocketkv -aof data.aof
```

Then from another terminal (`redis-cli` comes with Redis):

```
$ redis-cli
127.0.0.1:6379> SET name bob EX 100
OK
127.0.0.1:6379> GET name
"bob"
127.0.0.1:6379> INCR visits
(integer) 1
```

| Flag | Default | |
|---|---|---|
| `-host` | `127.0.0.1` | address to listen on |
| `-port` | `6379` | port to listen on |
| `-aof` | | file to log writes to, nothing is saved without it |
| `-fsync` | `everysec` | `always`, `everysec` or `no` |

## Commands

- `PING` `ECHO`
- `GET` `SET` (with `EX` `PX` `NX` `XX`) `DEL` `EXISTS` `INCR` `DECR` `DBSIZE`
- `EXPIRE` `PEXPIREAT` `TTL` `PERSIST`

`SELECT 0` and small parts of `COMMAND`, `CONFIG` and `CLIENT` are there so that `redis-cli` and other clients can connect.

## How it works

```
client -> goroutine per client -> channel -> one executor goroutine -> map
          (parse, write replies)                        |
                                                        +-> log file
```

**One goroutine owns the data.** Every client has its own goroutine for the network part, but all commands run in a single one. So every command is atomic and the data needs no locks. It never touches the network, a slow client can't block the others.

**Expiry.** Expired keys are removed when somebody reads them. Ten times a second a cleanup also checks a few random keys, and keeps going (for 5ms at most) while it finds many expired ones.

**The log.** Every change is added to the end of a file before the client gets its reply, and the file is read again at startup. It has results and not commands: `INCR` is saved as a `SET` with the new value, and `EX 100` as the exact time it ends, so a restart doesn't make a key live longer.

| `-fsync` | Synced to disk | What a power cut can lose |
|---|---|---|
| `always` | before every reply | nothing that was confirmed |
| `everysec` | once a second | about the last second |
| `no` | when the OS wants | whatever the OS didn't write yet |

With `always`, commands from different clients that are waiting at the same time share one sync.

**After a crash.** A half written record at the end of the log is removed at startup. If something in the middle is damaged the server refuses to start and doesn't touch the file. If a write or sync fails while running, the server stops, because after a failed fsync you can't trust the next one.

## Tests

```
make test    # vet and all tests with the race detector
make fuzz    # random input for the protocol parser
```

`cmd/pocketkv/crash_test.go` starts the real server, kills it with SIGKILL while 8 clients are writing, starts it again and checks that every confirmed write is still there.

## Benchmarks

Compared with Redis 8.12.2, both in the same Linux container on an Apple M5 (Docker Desktop). `redis-benchmark` with 50 clients, 100 byte values and 100,000 random keys. Median of 5 rounds, in requests per second.

| | pocketkv | Redis |
|---|---|---|
| SET, no log | 218,000 | 247,000 |
| GET, no log | 231,000 | 254,000 |
| SET, everysec | 220,000 | 245,000 |
| SET, always | 57,000 | 65,000 |
| SET, everysec, pipeline of 16 | 779,000 | 1,657,000 |
| GET, everysec, pipeline of 16 | 988,000 | 3,130,000 |

Without pipelining it gets to about 90% of Redis, but there the benchmark client is probably a big part of the limit for both. With pipelining Redis is 2 to 3 times faster. I think its because every command goes through the channel by itself, sending a whole pipeline at once is the next thing I would try.

Redis runs commands and network on one thread by default. pocketkv uses a goroutine per client for the network, so in the SET tests it kept about 3 cores busy and Redis about 1. The `always` numbers depend on the disk. In Docker on a Mac a sync is probably faster than on a real disk.

Run it yourself with `make build && ./scripts/bench.sh` (needs `redis-server` and `redis-benchmark`).

## Limits

- The log only grows, there is no compaction. Startup gets slower with it.
- Log records have no checksum, so damage inside a value is not noticed.
- I tested killed processes and a full log file, not a real power cut.
- A pipeline from one client syncs after every command with `always`.
- No password or TLS. It listens on localhost by default, keep it like that.
- Only strings, no lists, hashes or replication.
- Saving to a log doesn't work on Windows.
