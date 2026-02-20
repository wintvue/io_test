package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"time"
)

// Blocking I/O Echo Server
//
// This server handles connections sequentially on a single goroutine.
// While one client is being served, all other clients must wait in the
// TCP accept queue. This demonstrates the fundamental limitation of
// blocking I/O: the entire thread is stalled during read/write operations.
func main() {
	listener, err := net.Listen("tcp", ":9001")
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	defer listener.Close()

	fmt.Println("=== Blocking I/O Echo Server ===")
	fmt.Println("Listening on :9001")
	fmt.Println("Handles ONE client at a time — other clients must wait.")
	fmt.Println()

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}

		// Handle this connection directly on the main goroutine.
		// No new connections can be accepted until this one finishes.
		handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	remote := conn.RemoteAddr().String()
	log.Printf("[BLOCKING] new connection from %s", remote)

	conn.Write([]byte("Welcome to the BLOCKING echo server. Type something:\n"))

	buf := make([]byte, 1024)
	for {
		// This Read call BLOCKS the entire goroutine (and since we only
		// have one, the entire server) until data arrives or the client
		// disconnects.
		conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			if err == io.EOF {
				log.Printf("[BLOCKING] %s disconnected", remote)
			} else {
				log.Printf("[BLOCKING] read error from %s: %v", remote, err)
			}
			return
		}

		msg := string(buf[:n])
		log.Printf("[BLOCKING] received from %s: %q", remote, msg)

		// Simulate real work (DB query, computation, etc.) to make
		// the blocking behavior visible when multiple clients connect.
		time.Sleep(500 * time.Millisecond)

		// Echo back — this Write also blocks until the kernel buffer accepts
		// all the data.
		_, err = conn.Write([]byte("echo: " + msg))
		if err != nil {
			log.Printf("[BLOCKING] write error to %s: %v", remote, err)
			return
		}
	}
}
