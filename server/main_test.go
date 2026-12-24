package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// The requests of a pipeline do not end where the reads from the connection end,
// so an argument can arrive in several parts.
func TestReadClientSplitArguments(t *testing.T) {
	readers := []struct {
		name string
		wrap func(io.Reader) io.Reader
	}{
		{"pipeline longer than the read buffer", func(r io.Reader) io.Reader { return r }},
		{"one byte at a time", iotest.OneByteReader},
	}
	for _, reader := range readers {
		for _, size := range []int{0, 1, 90, 510, 511, 5000} {
			t.Run(fmt.Sprintf("%s, %d byte values", reader.name, size), func(t *testing.T) {
				const count = 100
				value := strings.Repeat("v", size)
				var stream bytes.Buffer
				for i := 0; i < count; i++ {
					fmt.Fprintf(&stream, "*3\r\n$3\r\nSET\r\n$6\r\nkey%03d\r\n$%d\r\n%s\r\n", i, size, value)
				}

				server := NewServer(0)
				r := bufio.NewReader(reader.wrap(&stream))
				req := &Request{buf: new(bytes.Buffer)}
				for i := 0; i < count; i++ {
					req.Reset()
					if err := server.ReadClient(r, req); err != nil {
						t.Fatalf("request %d: %v", i, err)
					}
					want := []string{"set", fmt.Sprintf("key%03d", i), value}
					if len(req.args) != len(want) {
						t.Fatalf("request %d: got %d arguments, want %d", i, len(req.args), len(want))
					}
					for j := range want {
						if string(req.args[j]) != want[j] {
							t.Fatalf("request %d: argument %d is %q, want %q", i, j, req.args[j], want[j])
						}
					}
				}
			})
		}
	}
}
