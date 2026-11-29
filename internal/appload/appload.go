// Package appload speaks AppLoad's backend protocol (https://github.com/asivery/rm-appload).
//
// AppLoad starts a backend with argv[1] set to the path of a SOCK_SEQPACKET unix socket it listens on, accepts one connection, and from then on
// both sides exchange messages. Each message is two packets: an 8-byte header holding the type and the body length as native-endian int32s,
// then the body as UTF-8. Read from AppLoad's src/protocol.h and src/management.cpp, and its Rust client (backends/appload-clients):
//
//   - AppLoad always sends the body packet, even an empty one, so the reader always reads one.
//   - AppLoad reads a body packet only when the length is above zero, so the writer never sends an empty one: AppLoad would read it as the
//     next header, get zero bytes, and terminate the app.
//   - Negative types are AppLoad's own (TypeTerminate, TypeNewCoordinator, TypeLostCoordinator). Frontends and backends define the rest.
//
// AppLoad's limit is 10 MiB, but Linux refuses a unix SEQPACKET message larger than the sender's send buffer (about 208 KiB by default) and,
// even with a forced buffer, fails to allocate one of several MiB. So a long message goes out as TypePart pieces of at most MaxPart bytes,
// cut on UTF-8 boundaries (AppLoad turns each packet into a QString on its own), followed by the last piece under the message's own type.
// Read puts them back together; the QML frontend must do the same.
package appload

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

const (
	// TypeTerminate is AppLoad closing the app; its body is "close". AppLoad closes the socket right after.
	TypeTerminate int32 = -1
	// TypeNewCoordinator is a frontend attaching; the body is the number of frontends now attached.
	TypeNewCoordinator int32 = -2
	// TypeLostCoordinator is a frontend going away; the body is the number of frontends still attached.
	TypeLostCoordinator int32 = -3

	// TypePart carries one piece of a longer message; the pieces are concatenated and end with a message of the real type.
	TypePart int32 = 1 << 30

	// MaxMessageLength is AppLoad's limit (MAX_MESSAGE_LENGTH); AppLoad drops the connection on a longer packet.
	MaxMessageLength = 10 * 1024 * 1024
	// MaxPart is the largest packet Write sends, far enough under Linux's default send buffer to need no privileges.
	MaxPart = 64 * 1024
	// MaxAssembled bounds a message reassembled from parts, so a peer cannot grow it without end.
	MaxAssembled = 64 * 1024 * 1024

	headerLength = 8
)

// ErrTooLong is returned for a packet over MaxMessageLength or a reassembled message over MaxAssembled.
var ErrTooLong = errors.New("appload: message too long")

// Message is one AppLoad message.
type Message struct {
	Type     int32
	Contents string
}

// PacketConn is a connection that keeps message boundaries: each Write is one packet and each Read returns one packet, zero-length included.
type PacketConn interface {
	ReadPacket(buf []byte) (int, error)
	WritePacket(p []byte) error
	Close() error
}

// Conn reads and writes AppLoad messages on a PacketConn. Reads must come from one goroutine; writes may come from any.
type Conn struct {
	pc      PacketConn
	writeMu sync.Mutex
	buf     []byte
	parts   strings.Builder
}

func NewConn(pc PacketConn) *Conn {
	return &Conn{pc: pc, buf: make([]byte, MaxMessageLength+1)}
}

// nativeEndian is the byte order AppLoad's C++ struct uses on the machine both run on.
var nativeEndian binary.ByteOrder = func() binary.ByteOrder {
	x := uint16(1)
	if *(*byte)(unsafe.Pointer(&x)) == 1 {
		return binary.LittleEndian
	}
	return binary.BigEndian
}()

// Read returns the next message, reassembled from its parts. io.EOF means AppLoad closed the connection.
func (c *Conn) Read() (Message, error) {
	for {
		m, err := c.readPacket()
		if err != nil {
			return Message{}, err
		}
		if m.Type == TypePart {
			if c.parts.Len()+len(m.Contents) > MaxAssembled {
				return Message{}, ErrTooLong
			}
			c.parts.WriteString(m.Contents)
			continue
		}
		if c.parts.Len() > 0 {
			c.parts.WriteString(m.Contents)
			m.Contents = c.parts.String()
			c.parts.Reset()
		}
		return m, nil
	}
}

func (c *Conn) readPacket() (Message, error) {
	n, err := c.pc.ReadPacket(c.buf[:headerLength])
	if err != nil {
		return Message{}, err
	}
	if n == 0 {
		return Message{}, io.EOF
	}
	if n != headerLength {
		return Message{}, fmt.Errorf("appload: header of %d bytes", n)
	}
	msgType := int32(nativeEndian.Uint32(c.buf[0:4]))
	length := int32(nativeEndian.Uint32(c.buf[4:8]))
	if length < 0 || length > MaxMessageLength {
		return Message{}, ErrTooLong
	}
	n, err = c.pc.ReadPacket(c.buf[:length+1])
	if err != nil {
		return Message{}, err
	}
	if n != int(length) {
		if n == 0 {
			return Message{}, io.EOF
		}
		return Message{}, fmt.Errorf("appload: body of %d bytes, header said %d", n, length)
	}
	return Message{Type: msgType, Contents: string(c.buf[:n])}, nil
}

// Write sends one message, in parts when it is longer than MaxPart. The parts of one message are never interleaved with another's.
func (c *Conn) Write(m Message) error {
	if m.Type == TypePart {
		return errors.New("appload: TypePart is reserved for message parts")
	}
	if len(m.Contents) > MaxAssembled {
		return ErrTooLong
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	rest := m.Contents
	for len(rest) > MaxPart {
		cut := MaxPart
		for cut > 0 && !utf8.RuneStart(rest[cut]) {
			cut--
		}
		if err := c.writePacket(TypePart, rest[:cut]); err != nil {
			return err
		}
		rest = rest[cut:]
	}
	return c.writePacket(m.Type, rest)
}

func (c *Conn) writePacket(msgType int32, contents string) error {
	var header [headerLength]byte
	nativeEndian.PutUint32(header[0:4], uint32(msgType))
	nativeEndian.PutUint32(header[4:8], uint32(len(contents)))
	if err := c.pc.WritePacket(header[:]); err != nil {
		return err
	}
	if len(contents) == 0 {
		return nil
	}
	if err := c.pc.WritePacket([]byte(contents)); err != nil {
		// The header went out without its body, so AppLoad would now read the next header as this body: the connection cannot recover.
		c.pc.Close()
		if errors.Is(err, syscall.EMSGSIZE) {
			return fmt.Errorf("appload: %d-byte packet exceeds the socket send buffer: %w", len(contents), err)
		}
		return err
	}
	return nil
}

func (c *Conn) Close() error { return c.pc.Close() }
