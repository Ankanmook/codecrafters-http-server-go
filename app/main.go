package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
)

// Ensures gofmt doesn't remove the "net" and "os" imports above (feel free to remove this!)
var _ = net.Listen
var _ = os.Exit

func main() {
	// You can use print statements as follows for debugging, they'll be visible when running tests.
	fmt.Println("Logs from your program will appear here!")

	// TODO: Uncomment the code below to pass the first stage

	l, err := net.Listen("tcp", "0.0.0.0:4221")
	if err != nil {
		fmt.Println("Failed to bind to port 4221")
		os.Exit(1)
	}

	conn, err := l.Accept()
	if err != nil {
		fmt.Println("Error accepting connection: ", err.Error())
		os.Exit(1)
	}

	_, path, _, err := getRequestLine(conn)

	if path == "/" {
		conn.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
	} else {
		conn.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
	}
	conn.Close()
}

func getRequestLine(conn net.Conn) (string, string, string, error) {
	line, err := bufio.NewReader(conn).ReadString('\n')

	if err != nil {
		// If an error occurs during reading (e.g., EOF, network error),
		// return the error.
		return "", "", "", fmt.Errorf("error reading line: %w", err)
	}

	parts := strings.Fields(line)

	if len(parts) != 3 {
		return "", "", "", fmt.Errorf("malformed request line: %s", line)
	}

	method := parts[0]
	path := parts[1]
	httpVersion := parts[2]

	return method, path, httpVersion, nil
}
