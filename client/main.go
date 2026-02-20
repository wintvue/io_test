package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

// Test client that spawns N concurrent connections to a server and measures
// how long it takes for all of them to complete a round-trip echo.
//
// Against the blocking server (port 9001), connections are serialised —
// total time ≈ N × single-connection time.
//
// Against the non-blocking servers (ports 9002, 9003), connections run in
// parallel — total time ≈ single-connection time (plus small overhead).

func main() {
	port := flag.Int("port", 9002, "server port to connect to")
	numClients := flag.Int("n", 5, "number of concurrent clients")
	flag.Parse()

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	fmt.Printf("Connecting %d clients to %s ...\n\n", *numClients, addr)

	start := time.Now()
	var wg sync.WaitGroup

	for i := 1; i <= *numClients; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			runClient(id, addr)
		}(i)
	}

	wg.Wait()
	elapsed := time.Since(start)

	fmt.Println()
	fmt.Printf("All %d clients finished in %s\n", *numClients, elapsed.Round(time.Millisecond))
	fmt.Printf("Average per client: %s\n", (elapsed / time.Duration(*numClients)).Round(time.Millisecond))
}

func runClient(id int, addr string) {
	t0 := time.Now()

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		log.Printf("client %d: connect error: %v", id, err)
		return
	}
	defer conn.Close()

	// Read the welcome banner.
	welcome := make([]byte, 256)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := conn.Read(welcome)
	if err != nil && err != io.EOF {
		log.Printf("client %d: read welcome error: %v", id, err)
		return
	}
	_ = welcome[:n]

	// Send a message and wait for the echo.
	msg := fmt.Sprintf("hello from client %d\n", id)
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte(msg)); err != nil {
		log.Printf("client %d: write error: %v", id, err)
		return
	}

	reply := make([]byte, 256)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err = conn.Read(reply)
	if err != nil && err != io.EOF {
		log.Printf("client %d: read echo error: %v", id, err)
		return
	}

	rtt := time.Since(t0)
	fmt.Printf("  client %d: got %q in %s\n", id, string(reply[:n]), rtt.Round(time.Millisecond))
}
