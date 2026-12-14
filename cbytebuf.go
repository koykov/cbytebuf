package cbytebuf

import (
	"bytes"
	"io"
	"strconv"

	"github.com/koykov/byteconv"
	"github.com/koykov/cbyte/v2"
)

// CByteBuf is a variable-size alloc-free buffer based on cbyte array.
// Also, no escapes to the heap since buffer doesn't contain any pointer.
type CByteBuf struct {
	// Header to manipulate buffer size and fast slice construction.
	h cbyte.SliceHeader
}

// MarshallerTo interface to write struct like Protobuf.
type MarshallerTo interface {
	Size() int
	MarshalTo(data []byte) (int, error)
}

// NewCByteBuf makes new buffer.
func NewCByteBuf() *CByteBuf {
	b := CByteBuf{}
	return &b
}

// Len returns length of the buffer.
func (b *CByteBuf) Len() int {
	return b.h.Len
}

// Cap returns capacity of the buffer.
func (b *CByteBuf) Cap() int {
	return b.h.Cap
}

// ReadFrom implements io.ReaderFrom.
func (b *CByteBuf) ReadFrom(r io.Reader) (n int64, err error) {
	for {
		if b.h.Data == 0 || b.h.Cap-b.h.Len < bytes.MinRead {
			if err = b.h.Grow(b.h.Len + max(b.h.Cap*2, b.h.Len+bytes.MinRead)); err != nil {
				return
			}
		}
		var m int
		m, err = r.Read(b.Bytes()[b.h.Len : b.h.Len+bytes.MinRead])
		if m < 0 {
			return n, ErrNegativeRead
		}
		n += int64(m)
		b.h.Len += m
		if err == io.EOF {
			err = nil
			return
		}
		if err != nil {
			return
		}
	}
}

// WriteTo implements io.WriterTo.
func (b *CByteBuf) WriteTo(w io.Writer) (int64, error) {
	n, err := w.Write(b.Bytes())
	return int64(n), err
}

// Write implements io.Writer.
func (b *CByteBuf) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if b.h.Data == 0 {
		// First write, need to create internal byte slice.
		// Check write after reset.
		if b.h.Cap == 0 {
			b.h.Cap = len(data)
		}
		// Allocate byte array.
		addr, err := cbyte.Init(b.h.Cap)
		if err != nil {
			return 0, err
		}
		b.h.Data = uintptr(addr)
		if b.h.Data == 0 {
			return 0, ErrBadAlloc
		}
	}

	if b.h.Len+len(data) > b.h.Cap {
		// Increase capacity of the byte array due to not enough space in it.
		err := b.Grow((b.h.Len + len(data)) * 2)
		if err != nil {
			return 0, err
		}
	}

	// Append data to the buffer.
	b.h.Len += cbyte.Memcpy(uint64(b.h.Data), uint64(b.h.Len), data)

	return len(data), ErrOk
}

// WriteMarshallerTo marshals data of struct implemented MarshallerTo interface into the buffer.
func (b *CByteBuf) WriteMarshallerTo(m MarshallerTo) (int, error) {
	if m == nil {
		return 0, ErrNilMarshaller
	}
	size := m.Size()
	if size == 0 {
		return 0, nil
	}
	if b.h.Data == 0 || b.h.Len+size > b.h.Cap {
		err := b.Grow((b.h.Len + size) * 2)
		if err != nil {
			return 0, err
		}
	}
	n, err := m.MarshalTo(b.Bytes()[b.h.Len : b.h.Len+size])
	if err != nil {
		return n, err
	}
	b.h.Len += n
	return n, nil
}

// WriteByte implements io.ByteWriter.
func (b *CByteBuf) WriteByte(c byte) error {
	var buf [1]byte
	buf[0] = c
	_, err := b.Write(buf[:])
	return err
}

// WriteString implements io.StringWriter.
func (b *CByteBuf) WriteString(s string) (int, error) {
	return b.Write(byteconv.S2B(s))
}

// WriteInt writes integer value in the buffer.
func (b *CByteBuf) WriteInt(i int64) (int, error) {
	buf, err := b.subBuf(32)
	if err != nil {
		return 0, err
	}
	buf = strconv.AppendInt(buf, i, 10)
	b.h.Len += len(buf)
	return len(buf), nil
}

// WriteUint writes unsigned integer value in the buffer.
func (b *CByteBuf) WriteUint(u uint64) (int, error) {
	buf, err := b.subBuf(32)
	if err != nil {
		return 0, err
	}
	buf = strconv.AppendUint(buf, u, 10)
	b.h.Len += len(buf)
	return len(buf), nil
}

// WriteFloat writes float value in the buffer.
func (b *CByteBuf) WriteFloat(f float64, prec int) (int, error) {
	// Check useless precision.
	if prec < 0 {
		prec = -1
	}
	if prec > 17 {
		prec = 17
	}
	// Calculate grow delta.
	delta := 327
	if prec >= 0 {
		delta = 311 + prec
	}
	buf, err := b.subBuf(delta)
	if err != nil {
		return 0, err
	}
	buf = strconv.AppendFloat(buf, f, 'f', prec, 64)
	b.h.Len += len(buf)
	return len(buf), nil
}

// WriteBool writes boolean value in the buffer.
func (b *CByteBuf) WriteBool(v bool) (int, error) {
	if v {
		return b.WriteString("true")
	} else {
		return b.WriteString("false")
	}
}

// Grow increases or decrease capacity of the buffer.
func (b *CByteBuf) Grow(cap int) error {
	if cap < 0 {
		return ErrNegativeCap
	}
	if cap == 0 {
		return nil
	}
	if b.h.Data != 0 && b.h.Cap >= cap {
		// Buffer has necessary space actually.
		return ErrOk
	}

	// Allocate memory.
	size := max(b.h.Cap, cap)
	if b.h.Data == 0 {
		// Grow after reset detected.
		// Allocate byte array.
		addr, err := cbyte.Init(size)
		if err != nil {
			return err
		}
		b.h.Data = uintptr(addr)
	} else {
		// Reallocate byte array.
		if err := b.h.Grow(size); err != nil {
			return err
		}
	}
	// Save new capacity.
	b.h.Cap = size
	if b.h.Len > b.h.Cap {
		// Trim length to new capacity.
		b.h.Len = b.h.Cap
	}
	if b.h.Data == 0 {
		return ErrBadAlloc
	}
	return ErrOk
}

// GrowDelta increases capacity of the buffer using delta value.
//
// Delta may be negative, but if delta will less than -capacity, the error will be triggered.
func (b *CByteBuf) GrowDelta(delta int) error {
	return b.Grow(b.h.Cap + delta)
}

// GrowLen increases length of the buffer.
//
// May increase capacity if needed.
func (b *CByteBuf) GrowLen(len int) error {
	if len < 0 {
		return ErrNegativeLen
	}
	if b.h.Data == 0 || b.h.Cap < len {
		err := b.Grow(len)
		if err != nil {
			return err
		}
	}
	b.h.Len = len
	return nil
}

// Bytes returns contents of the buffer.
func (b *CByteBuf) Bytes() []byte {
	return b.h.Bytes()
}

// AppendBytes appends buffer value to destination and return it.
func (b *CByteBuf) AppendBytes(dst []byte) []byte {
	return append(dst[:0], b.Bytes()...)
}

// Get the contents of the buffer as string.
func (b *CByteBuf) String() string {
	return byteconv.B2S(b.Bytes())
}

// AppendString appends buffer value to destination string and return it.
func (b *CByteBuf) AppendString(dst string) string {
	return byteconv.B2S(append(byteconv.S2B(dst)[:0], b.Bytes()...))
}

// ResetLen resets buffer length without releasing memory.
func (b *CByteBuf) ResetLen() {
	b.h.Len = 0
}

// Reset all data accumulated in buffer.
//
// This method made special to use together with pools.
// Using the buffer data after call this func may crash your app.
// Buffer capacity keeps to reduce amount of further CGO calls.
func (b *CByteBuf) Reset() {
	// sync.Pool may remove items in it without notifications, therefore need to release memory to prevent memory leaks.
	// If you want to reset buffer length and keep allocated memory and buffer's capacity, then use ResetLen() instead.
	b.release()
	b.h.Len = 0
}

// Release manually releases of the underlying byte array.
//
// Using the buffer data after call this func may crash your app.
// This method truncates buffer's capacity.
func (b *CByteBuf) Release() {
	b.release()
	b.h.Len = 0
	b.h.Cap = 0
}

// Internal release method.
func (b *CByteBuf) release() {
	if b.h.Data == 0 {
		return
	}
	// Free memory and reset pointer.
	b.h.Release()
	b.h.Data = 0
}

// Grow buffer and return new space as a sub-buffer.
func (b *CByteBuf) subBuf(len int) ([]byte, error) {
	if b.h.Data == 0 || b.h.Cap-b.h.Len < len {
		if err := b.Grow((b.h.Len + len) * 2); err != nil {
			return nil, err
		}
	}
	bufH := cbyte.SliceHeader{
		Data: b.h.Data + uintptr(b.h.Len),
		Len:  0,
		Cap:  len,
	}
	return bufH.Bytes(), nil
}
