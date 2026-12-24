package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/coocood/freecache"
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

// Every request of a pipeline gets exactly one reply, in order.
func TestReplies(t *testing.T) {
	large := strings.Repeat("v", 1024)
	requests := []struct {
		args []string
		want string
	}{
		{[]string{"SET", "k", "v"}, "+OK\r\n"},
		{[]string{"GET", "k"}, "$1\r\nv\r\n"},
		{[]string{"GET", "missing"}, "$-1\r\n"},
		{[]string{"INCR", "k"}, "-ERR unsupported command\r\n"},
		{[]string{"EXPIRE", "k", "10"}, "-ERR unsupported command\r\n"},
		{[]string{"SET", "k", "v", "NX"}, "-ERR unsupported command\r\n"},
		{[]string{"SET", "large", large}, "-ERR " + freecache.ErrLargeEntry.Error() + "\r\n"},
		{[]string{"SETEX", "large", "10", large}, "-ERR " + freecache.ErrLargeEntry.Error() + "\r\n"},
		{[]string{"SETEX", "k2", "10", "v"}, "+OK\r\n"},
		{[]string{"DEL", "k"}, ":1\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	}
	var stream, want bytes.Buffer
	for _, req := range requests {
		fmt.Fprintf(&stream, "*%d\r\n", len(req.args))
		for _, arg := range req.args {
			fmt.Fprintf(&stream, "$%d\r\n%s\r\n", len(arg), arg)
		}
		want.WriteString(req.want)
	}

	client, conn := net.Pipe()
	defer client.Close()
	client.SetDeadline(time.Now().Add(5 * time.Second))
	session := &Session{
		server:    NewServer(0),
		conn:      conn,
		reader:    bufio.NewReader(conn),
		replyChan: make(chan *bytes.Buffer, 100),
	}
	go session.readLoop()
	go session.writeLoop()
	go client.Write(stream.Bytes())

	got := make([]byte, want.Len())
	n, err := io.ReadFull(client, got)
	if string(got[:n]) != want.String() {
		t.Fatalf("got replies %q (error %v), want %q", got[:n], err, want.String())
	}
}
