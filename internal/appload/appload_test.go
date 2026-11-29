//go:build linux || darwin

package appload

import (
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// packetType is SOCK_SEQPACKET where it exists (Linux, as on the tablet) and SOCK_DGRAM on macOS; both keep packet boundaries.
func packetType() int {
	if runtime.GOOS == "linux" {
		return unix.SOCK_SEQPACKET
	}
	return unix.SOCK_DGRAM
}

func pair(t *testing.T) (backend *Conn, appload PacketConn) {
	t.Helper()
	a, b, err := SocketPair(packetType())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(); b.Close() })
	return NewConn(a), b
}

// sendAsAppLoad writes a message the way management.cpp's sendMessageTo does: header, then the body packet even when it is empty.
func sendAsAppLoad(t *testing.T, pc PacketConn, msgType int32, body string) {
	t.Helper()
	header := make([]byte, 8)
	binary.NativeEndian.PutUint32(header[0:4], uint32(msgType))
	binary.NativeEndian.PutUint32(header[4:8], uint32(len(body)))
	if err := pc.WritePacket(header); err != nil {
		t.Fatal(err)
	}
	if err := pc.WritePacket([]byte(body)); err != nil {
		t.Fatal(err)
	}
}

func readPacket(t *testing.T, pc PacketConn) []byte {
	t.Helper()
	buf := make([]byte, MaxPart+1)
	n, err := pc.ReadPacket(buf)
	if err != nil {
		t.Fatal(err)
	}
	return buf[:n]
}

func TestReadsAppLoadMessages(t *testing.T) {
	conn, appload := pair(t)
	sendAsAppLoad(t, appload, 7, `{"id":1}`)
	msg, err := conn.Read()
	if err != nil || msg.Type != 7 || msg.Contents != `{"id":1}` {
		t.Errorf("Read = %+v, %v", msg, err)
	}
}

// AppLoad sends a zero-length body packet for an empty message; it must not read as the end of the connection.
func TestReadsAnEmptyBody(t *testing.T) {
	conn, appload := pair(t)
	sendAsAppLoad(t, appload, 3, "")
	sendAsAppLoad(t, appload, 4, "after")
	if msg, err := conn.Read(); err != nil || msg.Type != 3 || msg.Contents != "" {
		t.Errorf("empty message = %+v, %v", msg, err)
	}
	if msg, err := conn.Read(); err != nil || msg.Type != 4 || msg.Contents != "after" {
		t.Errorf("next message = %+v, %v", msg, err)
	}
}

func TestReadsSystemMessages(t *testing.T) {
	conn, appload := pair(t)
	sendAsAppLoad(t, appload, -2, "1")
	sendAsAppLoad(t, appload, -3, "0")
	sendAsAppLoad(t, appload, -1, "close")
	for _, want := range []Message{{TypeNewCoordinator, "1"}, {TypeLostCoordinator, "0"}, {TypeTerminate, "close"}} {
		if msg, err := conn.Read(); err != nil || msg != want {
			t.Errorf("Read = %+v, %v; want %+v", msg, err, want)
		}
	}
}

// Header and body as two packets, native-endian int32s, as management.cpp reads them.
func TestWritesHeaderAndBodyAsTwoPackets(t *testing.T) {
	conn, appload := pair(t)
	if err := conn.Write(Message{Type: 2, Contents: "héllo"}); err != nil {
		t.Fatal(err)
	}
	header := readPacket(t, appload)
	if len(header) != 8 || int32(binary.NativeEndian.Uint32(header[0:4])) != 2 || binary.NativeEndian.Uint32(header[4:8]) != uint32(len("héllo")) {
		t.Fatalf("header % x", header)
	}
	if body := readPacket(t, appload); string(body) != "héllo" {
		t.Errorf("body %q", body)
	}
}

// AppLoad reads a body only when the length is above zero, so an empty message must be the header alone.
func TestWritesNoBodyPacketForAnEmptyMessage(t *testing.T) {
	conn, appload := pair(t)
	conn.Write(Message{Type: 5})
	conn.Write(Message{Type: 6, Contents: "x"})
	if header := readPacket(t, appload); int32(binary.NativeEndian.Uint32(header[0:4])) != 5 {
		t.Fatalf("first header % x", header)
	}
	if header := readPacket(t, appload); len(header) != 8 || int32(binary.NativeEndian.Uint32(header[0:4])) != 6 {
		t.Fatalf("an empty body packet came before the next header: % x", header)
	}
}

func TestRefusesToWriteOverTheAssembledLimit(t *testing.T) {
	conn, _ := pair(t)
	if err := conn.Write(Message{Type: 1, Contents: strings.Repeat("x", MaxAssembled+1)}); !errors.Is(err, ErrTooLong) {
		t.Errorf("err = %v, want ErrTooLong", err)
	}
}

func TestRefusesTheReservedPartType(t *testing.T) {
	conn, _ := pair(t)
	if err := conn.Write(Message{Type: TypePart, Contents: "x"}); err == nil {
		t.Error("a message of TypePart was written")
	}
}

// A long message goes out as parts of at most MaxPart bytes, cut between runes, and the last part carries the message's own type.
func TestSplitsALongMessageIntoPartsOnRuneBoundaries(t *testing.T) {
	conn, appload := pair(t)
	body := strings.Repeat("åäö€", MaxPart/3)
	go conn.Write(Message{Type: 2, Contents: body})
	var got strings.Builder
	for {
		header := readPacket(t, appload)
		msgType := int32(binary.NativeEndian.Uint32(header[0:4]))
		length := int(binary.NativeEndian.Uint32(header[4:8]))
		if length > MaxPart {
			t.Fatalf("a packet of %d bytes", length)
		}
		part := readPacket(t, appload)
		if !utf8.Valid(part) {
			t.Fatalf("part of type %d is not valid UTF-8 on its own", msgType)
		}
		got.Write(part)
		if msgType == 2 {
			break
		}
		if msgType != TypePart {
			t.Fatalf("type %d before the end", msgType)
		}
	}
	if got.String() != body {
		t.Errorf("reassembled %d bytes, want %d", got.Len(), len(body))
	}
}

func TestReadReassemblesParts(t *testing.T) {
	conn, appload := pair(t)
	sendAsAppLoad(t, appload, TypePart, "hel")
	sendAsAppLoad(t, appload, TypePart, "lo ")
	sendAsAppLoad(t, appload, 3, "world")
	sendAsAppLoad(t, appload, 4, "next")
	if msg, err := conn.Read(); err != nil || msg.Type != 3 || msg.Contents != "hello world" {
		t.Errorf("Read = %+v, %v", msg, err)
	}
	if msg, err := conn.Read(); err != nil || msg.Contents != "next" {
		t.Errorf("the parts leaked into the next message: %+v, %v", msg, err)
	}
}

func TestRejectsAHeaderOverTheLimit(t *testing.T) {
	conn, appload := pair(t)
	header := make([]byte, 8)
	binary.NativeEndian.PutUint32(header[0:4], 1)
	binary.NativeEndian.PutUint32(header[4:8], MaxMessageLength+1)
	// A header promising more than AppLoad's 10 MiB per packet is refused before reading on.
	appload.WritePacket(header)
	if _, err := conn.Read(); !errors.Is(err, ErrTooLong) {
		t.Errorf("err = %v, want ErrTooLong", err)
	}
}

func TestReadEndsWithEOFWhenAppLoadCloses(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a closed peer reads as EOF only on a connected SOCK_SEQPACKET socket")
	}
	conn, appload := pair(t)
	appload.Close()
	if _, err := conn.Read(); !errors.Is(err, io.EOF) {
		t.Errorf("err = %v, want io.EOF", err)
	}
}

// The whole round trip through a real socket: a message of several MiB, as a catalog reply can be, written and read back.
func TestLargeMessageArrivesWhole(t *testing.T) {
	writer, appload := pair(t)
	reader := NewConn(appload)
	body := strings.Repeat("y", 3*1024*1024+17)
	sent := make(chan error, 1)
	go func() { sent <- writer.Write(Message{Type: 9, Contents: body}) }()
	msg, err := reader.Read()
	if err != nil || msg.Type != 9 || len(msg.Contents) != len(body) {
		t.Errorf("got type %d, %d bytes, %v", msg.Type, len(msg.Contents), err)
	}
	if err := <-sent; err != nil {
		t.Errorf("Write: %v", err)
	}
}

// Replies and events are written from different goroutines; each header must stay next to its own body.
func TestConcurrentWritesKeepHeadersWithTheirBodies(t *testing.T) {
	a, b, err := SocketPair(packetType())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	defer b.Close()
	writer, reader := NewConn(a), NewConn(b)
	const n = 200
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := writer.Write(Message{Type: int32(i + 1), Contents: strings.Repeat("z", i+1)}); err != nil {
				t.Error(err)
			}
		}()
	}
	for range n {
		msg, err := reader.Read()
		if err != nil {
			t.Fatal(err)
		}
		if len(msg.Contents) != int(msg.Type) {
			t.Fatalf("type %d carried %d bytes", msg.Type, len(msg.Contents))
		}
	}
	wg.Wait()
}
