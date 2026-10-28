package adb

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// fakeRunner records invocations and replays a canned response.
type fakeRunner struct {
	out   []byte
	err   error
	calls [][]string
}

func (f *fakeRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	return f.out, f.err
}

func TestParseDevices(t *testing.T) {
	out := []byte("* daemon not running; starting now at tcp:5037\r\n" +
		"* daemon started successfully\r\n" +
		"List of devices attached\r\n" +
		"192.168.6.141:5555     device product:F68V1_0 model:F68V1_0 device:F68V1_0 transport_id:1\r\n" +
		"70417a1d               unauthorized transport_id:2\r\n" +
		"0123456789ABCDEF       no permissions; see [http://developer.android.com/tools/device.html] usb:1-1\r\n" +
		"\r\n")

	got := parseDevices(out)
	want := []Device{
		{Serial: "192.168.6.141:5555", State: "device", Model: "F68V1_0", Product: "F68V1_0"},
		{Serial: "70417a1d", State: "unauthorized"},
		{Serial: "0123456789ABCDEF", State: "no permissions"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDevices() =\n %+v\nwant\n %+v", got, want)
	}
	if !got[0].Ready() || got[1].Ready() {
		t.Errorf("Ready(): got %v/%v, want true/false", got[0].Ready(), got[1].Ready())
	}
}

func TestDeviceLabel(t *testing.T) {
	tests := []struct {
		dev  Device
		want string
	}{
		{Device{Serial: "abc", State: "device", Model: "F68"}, "F68 · abc"},
		{Device{Serial: "abc", State: "device"}, "abc"},
		{Device{Serial: "abc", State: "unauthorized"}, "abc (unauthorized)"},
	}
	for _, tt := range tests {
		if got := tt.dev.Label(); got != tt.want {
			t.Errorf("Label(%+v) = %q, want %q", tt.dev, got, tt.want)
		}
	}
}

func TestQuoteInputText(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "abc123", want: `'abc123'`},
		{in: "hello world", want: `'hello%sworld'`},
		{in: "a&b;c|d$(x)", want: `'a&b;c|d$(x)'`},
		{in: "it's", want: `'it'\''s'`},
		{in: "https://x.io/?a=1&b=2", want: `'https://x.io/?a=1&b=2'`},
		{in: "中文", wantErr: true},
		{in: "line1\nline2", wantErr: true},
	}
	for _, tt := range tests {
		got, err := quoteInputText(tt.in)
		if tt.wantErr {
			if !errors.Is(err, ErrUnsupportedText) {
				t.Errorf("quoteInputText(%q) error = %v, want ErrUnsupportedText", tt.in, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("quoteInputText(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestClientDevices(t *testing.T) {
	r := &fakeRunner{out: []byte("List of devices attached\nabc\tdevice\n")}
	devices, err := NewClient(r).Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Serial != "abc" {
		t.Fatalf("Devices() = %+v", devices)
	}
	if want := []string{"devices", "-l"}; !reflect.DeepEqual(r.calls[0], want) {
		t.Errorf("adb args = %v, want %v", r.calls[0], want)
	}
}

func TestClientSendLine(t *testing.T) {
	t.Run("types the text then presses enter in one shell call", func(t *testing.T) {
		r := &fakeRunner{}
		if err := NewClient(r).SendLine(context.Background(), "dev1", "A B"); err != nil {
			t.Fatal(err)
		}
		want := []string{"-s", "dev1", "shell", `input text 'A%sB' && input keyevent 66`}
		if len(r.calls) != 1 || !reflect.DeepEqual(r.calls[0], want) {
			t.Errorf("adb calls = %v, want [%v]", r.calls, want)
		}
	})

	t.Run("empty text still presses enter", func(t *testing.T) {
		r := &fakeRunner{}
		if err := NewClient(r).SendLine(context.Background(), "dev1", ""); err != nil {
			t.Fatal(err)
		}
		want := []string{"-s", "dev1", "shell", "input keyevent 66"}
		if !reflect.DeepEqual(r.calls[0], want) {
			t.Errorf("adb args = %v, want %v", r.calls[0], want)
		}
	})

	t.Run("rejects missing serial and untypeable text without calling adb", func(t *testing.T) {
		r := &fakeRunner{}
		c := NewClient(r)
		if err := c.SendLine(context.Background(), "", "x"); err == nil {
			t.Error("expected error for empty serial")
		}
		if err := c.SendLine(context.Background(), "dev1", "中"); !errors.Is(err, ErrUnsupportedText) {
			t.Errorf("error = %v, want ErrUnsupportedText", err)
		}
		if len(r.calls) != 0 {
			t.Errorf("adb was called: %v", r.calls)
		}
	})

	t.Run("propagates runner errors", func(t *testing.T) {
		boom := errors.New("boom")
		if err := NewClient(&fakeRunner{err: boom}).SendLine(context.Background(), "d", "x"); !errors.Is(err, boom) {
			t.Errorf("error = %v, want %v", err, boom)
		}
	})
}
