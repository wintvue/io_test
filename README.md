# Blocking I/O vs Non-Blocking I/O in Go

This project demonstrates the difference between **blocking** and **non-blocking** I/O models using TCP echo servers in Go.

## Project Structure

```
blocking/main.go              ← Blocking I/O server (sequential, single-goroutine)
nonblocking/main.go           ← Non-blocking I/O server (goroutines + channels)
nonblocking-syscall/main.go   ← Non-blocking I/O server (raw syscalls: O_NONBLOCK + select)
client/main.go                ← Test client that spawns concurrent connections
```

## Concepts

### Blocking I/O (`blocking/`)

The server runs entirely on a **single goroutine**. When it calls `conn.Read()`, the goroutine blocks until data arrives. While blocked on one client, **no other client can be accepted or served**.

- **Port:** 9001
- **Behavior:** Clients are served one at a time; others queue in the TCP backlog.
- **Analogy:** A single cashier at a shop — each customer must wait for the previous one to finish.

### Non-Blocking I/O — Goroutines + Channels (`nonblocking/`)

Each incoming connection is dispatched to its own **goroutine**. Under the hood, Go's runtime automatically uses `epoll` (Linux) or `kqueue` (macOS) to park goroutines that are waiting for I/O, waking them only when data is available. This gives you non-blocking performance with a synchronous coding style.

- **Port:** 9002
- **Behavior:** All clients are handled concurrently. Also includes a broadcast/chat feature via channels.
- **Analogy:** Many cashiers — each customer gets immediate service.

### Non-Blocking I/O — Raw Syscalls (`nonblocking-syscall/`)

This server drops down to `syscall.Socket`, `syscall.SetNonblock`, and `syscall.Select` to implement a single-threaded event loop — the same pattern used by Redis, Nginx, and Node.js internally.

- **Port:** 9003
- **Behavior:** Single OS thread multiplexes all connections using `select()`.
- **Note:** You would **never** write Go code this way in production — it exists purely to show what Go's runtime does for you automatically.

## How to Run

### 1. Start a server

```bash
# Blocking server
go run ./blocking/

# Non-blocking server (goroutines)
go run ./nonblocking/

# Non-blocking server (raw syscalls, macOS/Linux only)
go run ./nonblocking-syscall/
```

### 2. Run the test client

The client spawns N concurrent connections, sends a message from each, and measures total time.

```bash
# Test against blocking server (port 9001)
go run ./client/ -port 9001 -n 5

# Test against non-blocking server (port 9002)
go run ./client/ -port 9002 -n 5

# Test against syscall server (port 9003)
go run ./client/ -port 9003 -n 5
```

### 3. Interactive test with telnet/nc

You can also test manually:

```bash
# Open multiple terminals with:
nc localhost 9001   # or 9002, 9003
```

Against port 9001 (blocking), only one `nc` session will be active at a time. Against ports 9002/9003 (non-blocking), all sessions work simultaneously.

## Expected Results

| Server | 5 Concurrent Clients | Explanation |
|--------|---------------------|-------------|
| Blocking (9001) | ~sequential (slow) | Clients served one after another |
| Non-blocking goroutines (9002) | ~parallel (fast) | All clients served concurrently |
| Non-blocking syscall (9003) | ~parallel (fast) | Single-threaded event loop handles all |

## Key Takeaways

1. **Blocking I/O** ties up the calling thread/goroutine for the entire duration of an I/O operation.
2. **Non-blocking I/O** returns immediately (or signals readiness), allowing a single thread to manage many connections.
3. Go's standard `net` package already provides non-blocking I/O via its internal netpoller — the goroutine-based server is the idiomatic approach.
4. The syscall-based server shows what happens "under the hood" and mirrors how event-loop systems (libuv, libev, epoll loops) work.

## Contributing

Contributions are welcome! Feel free to open issues or submit pull requests.
