package serialio

import (
	"bytes"
	"sort"
	"testing"
)

func TestEncodePayload(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		enc     Encoding
		end     LineEnding
		want    []byte
		wantErr bool
	}{
		{name: "default signal as text", input: DefaultSignal, enc: EncodingText, end: EndingNone, want: []byte("1010")},
		{name: "text with CRLF", input: "AT", enc: EncodingText, end: EndingCRLF, want: []byte("AT\r\n")},
		{name: "hex with spaces", input: "0A 1f", enc: EncodingHex, end: EndingNone, want: []byte{0x0A, 0x1F}},
		{name: "hex with 0x and commas", input: "0x0A,0x1F", enc: EncodingHex, end: EndingLF, want: []byte{0x0A, 0x1F, '\n'}},
		{name: "odd hex digits", input: "ABC", enc: EncodingHex, end: EndingNone, wantErr: true},
		{name: "non hex", input: "xyz", enc: EncodingHex, end: EndingNone, wantErr: true},
		{name: "empty payload", input: "", enc: EncodingText, end: EndingNone, wantErr: true},
		{name: "empty payload with terminator is allowed", input: "", enc: EncodingText, end: EndingLF, want: []byte("\n")},
		{name: "unknown encoding", input: "1", enc: "base64", end: EndingNone, wantErr: true},
		{name: "unknown ending", input: "1", enc: EncodingText, end: "lfcr", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := EncodePayload(tt.input, tt.enc, tt.end)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !bytes.Equal(got, tt.want) {
				t.Errorf("got % X, want % X", got, tt.want)
			}
		})
	}
}

func TestNaturalOrder(t *testing.T) {
	names := []string{"COM10", "COM2", "COM1", "COM11", "COM3"}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	want := []string{"COM1", "COM2", "COM3", "COM10", "COM11"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("sorted = %v, want %v", names, want)
		}
	}
}

func TestPortLabel(t *testing.T) {
	if got := (Port{Name: "COM3"}).Label(); got != "COM3" {
		t.Errorf("Label() = %q", got)
	}
	if got := (Port{Name: "COM3", Description: "CH340"}).Label(); got != "COM3 · CH340" {
		t.Errorf("Label() = %q", got)
	}
}
