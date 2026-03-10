package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Ensures gofmt doesn't remove the "net" and "os" imports above (feel free to remove this!)
var _ = net.Listen
var _ = os.Exit

func main() {
	// You can use print statements as follows for debugging, they'll be visible when running tests.
	fmt.Println("Logs from your program will appear here!")

	// TODO: Uncomment the code below to pass the first stage

	var directory string
	for i, arg := range os.Args {
		if arg == "--directory" && i+1 < len(os.Args) {
			directory = os.Args[i+1]
			break
		}
	}

	l, err := net.Listen("tcp", "0.0.0.0:4221")
	if err != nil {
		fmt.Println("Failed to bind to port 4221")
		os.Exit(1)
	}

	for {
		conn, err := l.Accept()
		go handleConn(conn, directory, err)
	}
}

func handleConn(conn net.Conn, directory string, err error) {

	if err != nil {
		fmt.Println("Error accepting connection: ", err.Error())
		return
	}
	defer conn.Close() // close when function exits, not after each request
	reader := bufio.NewReader(conn)

	for {
		method, path, httpVersion, err := getRequest(reader)
		if err != nil {
			break // EOF or client disconnected — exit loop
		}

		header, err := getHeader(reader)
		if err != nil {
			break
		}

		contentType, contentLength, responseBody, hasResponseWithBody, contentEncoding, err := getResponseBody(path, header, directory, method, reader)

		connectionHeader := ""
		if header["Connection"] == "close" {
			connectionHeader = "Connection: close\r\n"
		}

		if method == "POST" && strings.HasPrefix(path, "/files/") {
			if err == nil {
				conn.Write([]byte(fmt.Sprintf("HTTP/1.1 201 Created\r\n%s\r\n", connectionHeader)))
			} else {
				conn.Write([]byte(fmt.Sprintf("HTTP/1.1 500 Internal Server Error\r\n%s\r\n", connectionHeader)))
			}
		} else if hasResponseWithBody {
			if contentType == "application/octet-stream" || contentType == "text/plain" {
				if contentEncoding == "gzip" {

					var buf bytes.Buffer
					gz := gzip.NewWriter(&buf)
					gz.Write([]byte(responseBody))
					gz.Close() // IMPORTANT: flushes gzip footer
					responseBody = string(buf.Bytes())
					contentLength = int32(len(buf.Bytes())) // compressed size, not original

					headers := fmt.Sprintf("%s 200 OK\r\nContent-Type: %s\r\nContent-Encoding: gzip\r\nContent-Length: %d\r\n%s\r\n",
						httpVersion, contentType, connectionHeader, contentLength)
					conn.Write([]byte(headers))
					conn.Write([]byte(responseBody)) // raw binary bytes

				} else {
					conn.Write([]byte(fmt.Sprintf("%s 200 OK\r\nContent-Type: %s\r\nContent-Length: %d\r\n%s\r\n%s",
						httpVersion, contentType, contentLength, connectionHeader, responseBody,
					)))
				}
			} else {
				conn.Write([]byte(fmt.Sprintf("HTTP/1.1 200 OK\r\n%s\r\n", connectionHeader)))
			}
		} else {
			conn.Write([]byte(fmt.Sprintf("HTTP/1.1 404 Not Found\r\n%s\r\n", connectionHeader)))
		}

		if header["Connection"] == "close" {
			break
		}
	}
}

func getHeader(reader *bufio.Reader) (map[string]string, error) {

	headers := make(map[string]string)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("error reading header: %w", err)
		}

		// stop when we hit the blank line
		if line == "\r\n" {
			break
		}

		// parse the line here (next step)
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := parts[0]
			value := strings.TrimSpace(parts[1])
			headers[key] = value
		}
	}

	return headers, nil
}

func getRequest(reader *bufio.Reader) (string, string, string, error) {
	line, err := reader.ReadString('\n')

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

func getResponseBody(path string, header map[string]string, directory string, method string, reader io.Reader) (string, int32, string, bool, string, error) {
	const prefix = "/echo/"
	var responseBody string
	contentType := "text/plain"
	contentEncoding := ""

	encodings, encodingExists := header["Accept-Encoding"]
	if encodingExists {
		parts := strings.Split(encodings, ",")
		hasGzip := false
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "gzip" {
				hasGzip = true
				break
			}
		}
		if hasGzip {
			contentEncoding = "gzip"
		} else {
			contentEncoding = "invalid-encoding"
		}
	}

	// POST /files/{filename} — write file
	if method == "POST" && strings.HasPrefix(path, "/files/") {
		contentLength, err := strconv.Atoi(header["Content-Length"])
		if err != nil {
			return "", 0, "", false, contentEncoding, fmt.Errorf("Bad Request")
		}
		buf := make([]byte, contentLength)
		io.ReadFull(reader, buf)
		filename := strings.TrimPrefix(path, "/files/")
		fullPath := filepath.Join(directory, filename)
		err = os.WriteFile(fullPath, buf, 0644)
		if err != nil {
			return "", 0, "", false, contentEncoding, fmt.Errorf("failed to write file: %w", err)
		}
		return "", 0, "", false, contentEncoding, nil
	}

	// GET routing...
	if path == "/" {
		return "", 0, "", true, contentEncoding, nil
	}

	if path == "/user-agent" {
		responseBody = header["User-Agent"]
	} else if strings.HasPrefix(path, prefix) {
		responseBody = strings.TrimPrefix(path, prefix)
	} else if strings.HasPrefix(path, "/files/") {
		filename := strings.TrimPrefix(path, "/files/")
		fullPath := filepath.Join(directory, filename)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return "", 0, "", false, contentEncoding, err // early return on error
		}
		contentType = "application/octet-stream"
		responseBody = string(data) // no else needed — we already returned above
	} else {
		return "", 0, "", false, contentEncoding, fmt.Errorf("not found: %s", path)
	}

	contentLength := len(responseBody)
	return contentType, int32(contentLength), responseBody, true, contentEncoding, nil

}
