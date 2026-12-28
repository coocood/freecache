package freecache

import (
	"testing"
)

func TestRingBufWriteAfterResize(t *testing.T) {
	for _, tt := range []struct {
		name    string
		written string
		newSize int
		want    string
	}{
		{"grow a partly filled buffer", "abcdef", 16, "abcdefXYZ"},
		{"grow a full buffer", "abcdefgh", 16, "abcdefghXYZ"},
		{"grow a wrapped buffer", "0123abcdefgh", 16, "abcdefghXYZ"},
		{"shrink to more than the data", "abc", 6, "abcXYZ"},
		{"shrink to less than the data", "abcdefgh", 4, "hXYZ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rb := NewRingBuf(8, 0)
			for i := range []byte(tt.written) {
				if _, err := rb.Write([]byte(tt.written[i : i+1])); err != nil {
					t.Fatal(err)
				}
			}
			rb.Resize(tt.newSize)
			if _, err := rb.Write([]byte("XYZ")); err != nil {
				t.Fatal(err)
			}

			got := make([]byte, rb.End()-rb.Begin())
			if _, err := rb.ReadAt(got, rb.Begin()); err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRingBufResizeToZero(t *testing.T) {
	rb := NewRingBuf(8, 0)
	if _, err := rb.Write([]byte("abcdef")); err != nil {
		t.Fatal(err)
	}
	rb.Resize(0)
	if rb.Size() != 0 || rb.Begin() != rb.End() {
		t.Fatalf("got size %d with data from %d to %d, want an empty buffer", rb.Size(), rb.Begin(), rb.End())
	}

	rb.Resize(8)
	if _, err := rb.Write([]byte("XYZ")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, rb.End()-rb.Begin())
	if _, err := rb.ReadAt(got, rb.Begin()); err != nil {
		t.Fatal(err)
	}
	if string(got) != "XYZ" {
		t.Fatalf("got %q, want %q", got, "XYZ")
	}
}

func TestRingBuf(t *testing.T) {
	rb := NewRingBuf(16, 0)
	for i := 0; i < 2; i++ {
		rb.Write([]byte("fghibbbbccccddde"))
		rb.Write([]byte("fghibbbbc"))
		rb.Resize(16)
		off := rb.Evacuate(9, 3)
		t.Log(string(rb.Dump()))
		if off != rb.End()-3 {
			t.Log(string(rb.Dump()), rb.End())
			t.Fatalf("off got %v", off)
		}
		off = rb.Evacuate(15, 5)
		t.Log(string(rb.Dump()))
		if off != rb.End()-5 {
			t.Fatalf("off got %v", off)
		}
		rb.Resize(64)
		rb.Resize(32)
		data := make([]byte, 5)
		rb.ReadAt(data, off)
		if string(data) != "efghi" {
			t.Fatalf("read at should be efghi, got %v", string(data))
		}

		off = rb.Evacuate(0, 10)
		if off != -1 {
			t.Fatal("evacutate out of range offset should return error")
		}

		/* -- After reset the buffer should behave exactly the same as a new one.
		 *    Hence, run the test once more again with reset buffer. */
		rb.Reset(0)
	}
}
