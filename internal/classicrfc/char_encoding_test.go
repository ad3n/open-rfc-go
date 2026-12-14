// SPDX-License-Identifier: Apache-2.0

package classicrfc

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ad3n/open-rfc-go/internal/value"
)

func TestEncodeAbapCharIntoMatchesUTF16(t *testing.T) {
	for prefix := range 65 {
		for _, suffix := range []string{"", "x\x00", "øABCDEFGH", "😀世界abcdefghijklmnop", "xyz😀"} {
			text := strings.Repeat("A", prefix) + suffix
			width := len(utf16.Encode([]rune(text)))
			for _, padding := range []int{0, 1, 7, 8, 16, 31} {
				want := u16(text + strings.Repeat(" ", padding))
				dst := bytes.Repeat([]byte{0xff}, (width+padding)*2+3)
				if err := EncodeAbapCharInto(dst[1:len(dst)-2], text); err != nil {
					t.Fatal(err)
				}

				if !bytes.Equal(dst[1:len(dst)-2], want) || dst[0] != 0xff || dst[len(dst)-2] != 0xff || dst[len(dst)-1] != 0xff {
					t.Fatalf("prefix %d, suffix %q, padding %d: got %x, want %x between guard bytes", prefix, suffix, padding, dst, want)
				}
			}
		}
	}
}

func TestEncodeAbapCharIntoRejectsInvalidTextBeforeWriting(t *testing.T) {
	dst := bytes.Repeat([]byte{0x7a}, 40)
	before := bytes.Clone(dst)
	for _, tc := range []struct {
		input string
		err   error
	}{
		{strings.Repeat("A", 16) + "\xff", value.ErrScalarText},
		{strings.Repeat("A", 20) + "😀", ErrRange},
	} {
		if err := EncodeAbapCharInto(dst, tc.input); !errors.Is(err, tc.err) {
			t.Fatalf("got %v, want %v", err, tc.err)
		}

		if !bytes.Equal(dst, before) {
			t.Fatalf("destination modified after rejecting %q", tc.input)
		}
	}
}

func BenchmarkEncodeAbapCharInto(b *testing.B) {
	for _, tc := range []struct {
		name  string
		text  string
		width int
	}{
		{"ASCII8", "SAP123AB", 8},
		{"ASCII64", strings.Repeat("SAP123AB", 8), 64},
		{"ASCII64Padded512", strings.Repeat("SAP123AB", 8), 512},
		{"ASCII256", strings.Repeat("SAP123AB", 32), 256},
		{"UnicodeFirst", "世界" + strings.Repeat("x", 62), 64},
		{"UnicodeTail", strings.Repeat("x", 62) + "😀", 64},
	} {
		b.Run(tc.name, func(b *testing.B) {
			dst := make([]byte, tc.width*2)
			b.ReportAllocs()
			for b.Loop() {
				if err := EncodeAbapCharInto(dst, tc.text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
