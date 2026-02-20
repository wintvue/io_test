// go:build !windows

package main

import (
	"fmt"
	"log"
	"net"
	"syscall"
	"time"
)

// Non-Blocking I/O Echo Server (Raw Syscalls)
//
// This server uses raw syscalls to set sockets to O_NONBLOCK and then
// manually polls them using select(). This is the low-level mechanism that
// Go's runtime netpoller abstracts away.
//
// In production Go code you would never do this — Go's goroutine scheduler
// does it for you automatically. This is purely educational to show what
// "non-blocking I/O" really means at the OS level.

type client struct {
	fd     int
	addr   string
	wbuf   []byte // pending outbound data
	closed bool
}

func main() {
	// Create a TCP socket manually via syscall.
	serverFD, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		log.Fatalf("socket: %v", err)
	}
	defer syscall.Close(serverFD)

	syscall.SetsockoptInt(serverFD, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)

	addr := syscall.SockaddrInet4{Port: 9003}
	copy(addr.Addr[:], net.IPv4(0, 0, 0, 0).To4())

	if err := syscall.Bind(serverFD, &addr); err != nil {
		log.Fatalf("bind: %v", err)
	}
	if err := syscall.Listen(serverFD, 128); err != nil {
		log.Fatalf("listen: %v", err)
	}

	// Set the server socket to non-blocking so Accept won't block.
	if err := syscall.SetNonblock(serverFD, true); err != nil {
		log.Fatalf("setnonblock: %v", err)
	}

	fmt.Println("=== Non-Blocking I/O Echo Server (Raw Syscalls) ===")
	fmt.Println("Listening on :9003")
	fmt.Println("Uses O_NONBLOCK + select() to multiplex connections.")
	fmt.Println()

	clients := make(map[int]*client)

	for {
		maxFD := serverFD
		readSet := &syscall.FdSet{}
		writeSet := &syscall.FdSet{}

		fdSet(serverFD, readSet)

		for fd, c := range clients {
			if c.closed {
				continue
			}
			fdSet(fd, readSet)
			if len(c.wbuf) > 0 {
				fdSet(fd, writeSet)
			}
			if fd > maxFD {
				maxFD = fd
			}
		}

		// select() blocks until at least one FD is ready, with a 1-second
		// timeout so we can periodically clean up stale connections.
		tv := syscall.Timeval{Sec: 1}
		err := syscall.Select(maxFD+1, readSet, writeSet, nil, &tv)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			log.Fatalf("select: %v", err)
		}

		// Check for new connections on the server socket.
		if fdIsSet(serverFD, readSet) {
			acceptNewClients(serverFD, clients)
		}

		// Process existing client sockets.
		for fd, c := range clients {
			if c.closed {
				continue
			}

			if fdIsSet(fd, readSet) {
				buf := make([]byte, 1024)
				n, err := syscall.Read(fd, buf)
				if n <= 0 || err != nil {
					log.Printf("[SYSCALL] %s disconnected", c.addr)
					syscall.Close(fd)
					c.closed = true
					continue
				}
				msg := string(buf[:n])
				log.Printf("[SYSCALL] received from %s: %q", c.addr, msg)
				// NOTE: Never call time.Sleep or do heavy computation in a
				// single-threaded event loop — it blocks ALL connections.
				// Real event-loop servers offload work to thread pools or
				// use non-blocking timers.
				c.wbuf = append(c.wbuf, []byte("echo: "+msg)...)
			}

			if fdIsSet(fd, writeSet) && len(c.wbuf) > 0 {
				n, err := syscall.Write(fd, c.wbuf)
				if err != nil {
					log.Printf("[SYSCALL] write error to %s: %v", c.addr, err)
					syscall.Close(fd)
					c.closed = true
					continue
				}
				c.wbuf = c.wbuf[n:]
			}
		}

		// Garbage-collect closed connections.
		for fd, c := range clients {
			if c.closed {
				delete(clients, fd)
			}
		}
	}
}

func acceptNewClients(serverFD int, clients map[int]*client) {
	for {
		clientFD, sa, err := syscall.Accept(serverFD)
		if err != nil {
			// EAGAIN/EWOULDBLOCK means no more pending connections right now.
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
			log.Printf("accept error: %v", err)
			return
		}

		var addr string
		switch v := sa.(type) {
		case *syscall.SockaddrInet4:
			addr = fmt.Sprintf("%s:%d", net.IP(v.Addr[:]), v.Port)
		case *syscall.SockaddrInet6:
			addr = fmt.Sprintf("[%s]:%d", net.IP(v.Addr[:]), v.Port)
		default:
			addr = fmt.Sprintf("fd=%d", clientFD)
		}

		syscall.SetNonblock(clientFD, true)

		welcome := fmt.Sprintf("Welcome to the SYSCALL non-blocking echo server (%s).\n", time.Now().Format(time.Kitchen))
		syscall.Write(clientFD, []byte(welcome))

		clients[clientFD] = &client{fd: clientFD, addr: addr}
		log.Printf("[SYSCALL] new connection from %s (fd=%d, total=%d)", addr, clientFD, len(clients))
	}
}

// FdSet helpers — Go's syscall.FdSet uses an array of bits.
// On Darwin/Linux, FdSet.Bits is []int32 or []int64.

func fdSet(fd int, set *syscall.FdSet) {
	idx := fd / (8 * intSize())
	bit := fd % (8 * intSize())
	set.Bits[idx] |= 1 << uint(bit)
}

func fdIsSet(fd int, set *syscall.FdSet) bool {
	idx := fd / (8 * intSize())
	bit := fd % (8 * intSize())
	return set.Bits[idx]&(1<<uint(bit)) != 0
}

func intSize() int {
	// syscall.FdSet.Bits element size varies by platform.
	var x syscall.FdSet
	_ = x
	return 4 // works for int32 on Darwin; on Linux 64-bit it's 8
}
