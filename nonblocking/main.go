package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

// Non-Blocking I/O Echo Server (Goroutines + Channels)
//
// This server spawns a new goroutine for each connection, allowing
// concurrent handling of multiple clients. Under the hood, Go's runtime
// uses epoll/kqueue to multiplex all goroutine I/O onto a small number
// of OS threads — giving us non-blocking semantics with blocking-style code.
//
// A broadcast channel is used to fan-out messages to all connected clients,
// demonstrating channel-based multiplexing.
func main() {
	listener, err := net.Listen("tcp", ":9002")
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	defer listener.Close()

	fmt.Println("=== Non-Blocking I/O Echo Server (Goroutines + Channels) ===")
	fmt.Println("Listening on :9002")
	fmt.Println("Handles MANY clients concurrently via goroutines.")
	fmt.Println()

	var (
		mu      sync.Mutex
		clients = make(map[string]chan string)
	)

	register := func(addr string, ch chan string) {
		mu.Lock()
		clients[addr] = ch
		mu.Unlock()
		log.Printf("[NON-BLOCK] %s joined (%d active)", addr, len(clients))
	}

	unregister := func(addr string) {
		mu.Lock()
		if ch, ok := clients[addr]; ok {
			close(ch)
			delete(clients, addr)
		}
		mu.Unlock()
		log.Printf("[NON-BLOCK] %s left (%d active)", addr, len(clients))
	}

	broadcast := func(from string, msg string) {
		mu.Lock()
		defer mu.Unlock()
		for addr, ch := range clients {
			if addr == from {
				continue
			}
			select {
			case ch <- fmt.Sprintf("[%s]: %s", from, msg):
			default:
				// Drop message if the client's channel buffer is full.
			}
		}
	}

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}

		// Each connection gets its own goroutine — Accept() returns immediately
		// and we can handle the next incoming connection right away.
		go handleConnection(conn, register, unregister, broadcast)
	}
}

func handleConnection(
	conn net.Conn,
	register func(string, chan string),
	unregister func(string),
	broadcast func(string, string),
) {
	defer conn.Close()
	remote := conn.RemoteAddr().String()

	outgoing := make(chan string, 16)
	register(remote, outgoing)
	defer unregister(remote)

	conn.Write([]byte("Welcome to the NON-BLOCKING echo server (chat mode). Type something:\n"))

	// Writer goroutine: drains the outgoing channel and writes to the socket.
	// This lets us decouple reading from writing using Go's select.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for msg := range outgoing {
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := conn.Write([]byte(msg)); err != nil {
				return
			}
		}
	}()

	buf := make([]byte, 1024)
	for {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			if err != io.EOF {
				log.Printf("[NON-BLOCK] read error from %s: %v", remote, err)
			}
			return
		}

		msg := string(buf[:n])
		log.Printf("[NON-BLOCK] received from %s: %q", remote, msg)

		// Same simulated work as the blocking server — but since each
		// connection runs in its own goroutine, all sleeps happen in parallel.
		time.Sleep(500 * time.Millisecond)

		// Echo back to sender.
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := conn.Write([]byte("echo: " + msg)); err != nil {
			return
		}

		// Broadcast to all other connected clients.
		broadcast(remote, msg)
	}
}
