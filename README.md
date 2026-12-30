# pocketkv

[![ci](https://github.com/madhav-02/pocketkv/actions/workflows/ci.yml/badge.svg)](https://github.com/madhav-02/pocketkv/actions/workflows/ci.yml)

A small version of Redis, written in Go on raw TCP sockets with only the standard library.

It keeps keys and values in memory and speaks the same protocol as Redis, so you can use `redis-cli` with it. Keys can expire, and everything is saved to a log file so the data is still there after a crash.

I wanted to understand what really happens between `SET name bob` and `OK`, so I built it. It's a learning project, for real work use Redis.

**In short**

- 13 Redis commands, pipelining and key expiry
- 223,000 SETs per second one at a time, 2.7 million in pipelines of 16 ([how I measured](#benchmarks))
- killed 600+ times in the middle of writes, no confirmed write was lost ([how I tested](#testing))

## Try it

You need Go 1.27.5 or newer, and `redis-cli` which comes with Redis.

```
git clone https://github.com/madhav-02/pocketkv.git
cd pocketkv
make build
./bin/pocketkv -aof data.aof
```

In another terminal:

```
$ redis-cli
127.0.0.1:6379> SET name bob EX 100
OK
127.0.0.1:6379> INCR visits
(integer) 1
```

Now kill the server, start it again with the same command, and `GET name` still works.

| Flag | Default | |
|---|---|---|
| `-host` | `127.0.0.1` | address to listen on |
| `-port` | `6379` | port to listen on |
| `-aof` | | log file, nothing is saved without it |
| `-fsync` | `everysec` | `always`, `everysec` or `no`, see [below](#2-how-often-to-sync-to-disk) |

Commands: `PING` `ECHO` `GET` `SET` (with `EX` `PX` `NX` `XX`) `DEL` `EXISTS` `INCR` `DECR` `DBSIZE` `EXPIRE` `PEXPIREAT` `TTL` `PERSIST`

## How it works

```
client 1 -> goroutine \
client 2 -> goroutine  -> channel -> executor -> map in memory
client 3 -> goroutine /              (only one)     |
                                                    +-> log file
```

What happens with `SET name bob`:

1. The client's goroutine reads bytes from the socket and parses the command. TCP has no messages, so it can arrive in pieces or together with others.
2. It sends the command over a channel to the executor, the only goroutine that touches the data.
3. The executor changes the map and adds the change to the log.
4. Only after the log is written, the client's goroutine sends `OK`.

## Tradeoffs

### 1. One goroutine for all the data

The other option was a map with locks and every client working on it directly.

I went with one goroutine because every command is then atomic for free. `INCR` can't lose an update, and there are no locks to get wrong. The commands are tiny, so running them is not the slow part.

**The cost:** commands never run in parallel, and every trip over the channel takes time. The trip was a real problem. At first each command made its own trip, and Redis was 3 times faster with pipelines. Now everything a client has already sent goes in one trip:

| Pipelines of 16, no log | Before | After |
|---|---|---|
| SET | 915,000/s | 2,743,000/s |
| GET | 937,000/s | 2,721,000/s |

### 2. How often to sync to disk

Writing to a file only gives the data to the OS. It's really on the disk after an `fsync`, and that is slow. So its a choice between speed and safety, and I made it a flag like Redis does:

| `-fsync` | When | A power cut can lose | SETs per second |
|---|---|---|---|
| `always` | before every reply | nothing that was confirmed | 57,000 |
| `everysec` | once a second | about the last second | 223,000 |
| `no` | when the OS wants | whatever it didn't write yet | not in this benchmark |

`everysec` is the default. It's almost as fast as saving nothing, and for most things that live in a store like this losing one second is ok.

To make `always` usable, commands that are waiting at the same time share one sync. For one client sending 500 SETs in a pipeline on my MacBook, that went from 1,850 ms to 5 ms.

### 3. Saving results and not commands

`INCR visits` is saved as `SET visits 5`, and `EX 100` as the exact time when it ends. Loading is then just putting values back, and a restart doesn't give a key extra time to live.

**The cost:** the log only grows. A counter that was changed a million times is a million records, even if only the last one matters. A million small records (44 MB) load in about 0.2 seconds, so its ok for a while, but rewriting the log is the first thing I would add.

### 4. Removing expired keys

A timer for every key would be exact but expensive with many keys. Checking only when somebody reads a key is cheap, but keys nobody reads would stay in memory forever.

I do two things, same as Redis: check on every read, and 10 times a second look at a few random keys. If many of those are expired it continues, but for 5 ms at most so clients don't have to wait long.

**The cost:** an expired key can stay in memory for a bit. Nobody can read it, but `DBSIZE` still counts it. When I let 500,000 keys expire at the same moment they were gone in about 2 seconds, and the slowest request in that time took about 5 ms.

### 5. Stop when something is wrong with the log

If a write or a sync fails, the server stops and doesn't try again. After a failed `fsync` the OS can throw the data away and say the next one was fine, so a retry could hide lost data.

At startup, half a record at the end is normal after a crash, so it gets removed. Damage in the middle is not normal. Then the server refuses to start and doesn't touch the file.

**The cost:** a full disk takes the server down. I prefer that over saying `OK` for something that isn't saved.

## Benchmarks

Compared with Redis 8.12.2, both in the same Linux container on an Apple M5 (Docker Desktop). `redis-benchmark` with 50 clients, 100 byte values and 100,000 random keys. Median of 5 rounds, in requests per second.

| | pocketkv | Redis |
|---|---|---|
| SET, no log | 223,000 | 251,000 |
| GET, no log | 231,000 | 257,000 |
| SET, everysec | 223,000 | 247,000 |
| SET, always | 57,000 | 64,000 |
| SET, no log, pipeline of 16 | 2,743,000 | 2,743,000 |
| GET, no log, pipeline of 16 | 2,721,000 | 3,101,000 |
| SET, everysec, pipeline of 16 | 2,262,000 | 1,747,000 |
| SET, always, pipeline of 16 | 682,000 | 620,000 |

Some things to know before reading too much into it:

- **Redis does this with 1 CPU core.** pocketkv used 3 to 3.6 in the SET tests, because the network part runs on many goroutines. Per core Redis is much better.
- The slowest 1% of requests are slower than in Redis in most of the tests.
- Without pipelining, `redis-benchmark` itself is probably a big part of the limit for both.
- The `always` numbers depend on the disk. In Docker on a Mac a sync is probably faster than on a real disk.

Run it yourself with `make build && ./scripts/bench.sh`. It needs `redis-server` and `redis-benchmark`.

## Testing

```
make test    # vet and all tests with the race detector
make fuzz    # random input for the protocol parser
```

- **Crash test.** Starts the real server, kills it with SIGKILL while 8 clients are writing, starts it again and checks every write that got an `OK`. I ran it for more than 600 kills. I also broke the server on purpose, for example saying `OK` before writing the log, to see that the test notices.
- **Compared with real Redis.** Sent 100,000 random commands to both, the replies were the same. The differences I know about are small: `SET` with `EX` given twice is an error here, and the unknown command error is shorter.
- **Half written logs.** A test cuts a log at every possible byte and loads it.

## What it can't do

- The log is never made smaller.
- Records have no checksum, so damage inside a value is not noticed.
- I tested killed processes and a log that can't grow, not a real power cut.
- No password or TLS. It only listens on localhost by default, better keep it like that.
- Only strings. No lists, hashes or replication.
- Saving to a log doesn't work on Windows.

## Code

```
cmd/pocketkv      flags, start and stop, crash test
internal/resp     the Redis protocol
internal/server   connections, executor, commands
internal/store    the map and expiry
internal/aof      the log: write, sync, load
```
