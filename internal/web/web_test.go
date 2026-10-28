package web

import (
	"context"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ugate-dev-desktop/internal/adb"
	"ugate-dev-desktop/internal/overlay"
	"ugate-dev-desktop/internal/qr"
	"ugate-dev-desktop/internal/scan"
	"ugate-dev-desktop/internal/serialio"
)

type fakeDevices struct {
	devices []adb.Device
	listErr error
	sendErr error
	sent    []string // "serial|text"
}

func (f *fakeDevices) Devices(context.Context) ([]adb.Device, error) { return f.devices, f.listErr }
func (f *fakeDevices) SendLine(_ context.Context, serial, text string) error {
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, serial+"|"+text)
	return nil
}

type fakeScanner struct {
	res   scan.Result
	err   error
	scans int
}

func (f *fakeScanner) Scan(context.Context) (scan.Result, error) {
	f.scans++
	return f.res, f.err
}
func (f *fakeScanner) LastImage() (image.Image, bool) {
	return image.NewRGBA(image.Rect(0, 0, 2, 2)), true
}

type fakeRegions struct {
	hasShot   bool
	submitErr error
	submitted []image.Rectangle
	monitors  []int
	cancelled int
}

func (f *fakeRegions) Shot(int) (image.Image, bool) {
	return image.NewRGBA(image.Rect(0, 0, 4, 4)), f.hasShot
}
func (f *fakeRegions) Submit(monitor int, area image.Rectangle) error {
	f.monitors = append(f.monitors, monitor)
	f.submitted = append(f.submitted, area)
	return f.submitErr
}
func (f *fakeRegions) Cancel() { f.cancelled++ }

type fakeSerial struct {
	ports   []serialio.Port
	writeEr error
	cfg     serialio.Config
	data    []byte
}

func (f *fakeSerial) List() ([]serialio.Port, error) { return f.ports, nil }
func (f *fakeSerial) Write(_ context.Context, cfg serialio.Config, data []byte) error {
	f.cfg, f.data = cfg, data
	return f.writeEr
}

type fixture struct {
	srv     http.Handler
	devices *fakeDevices
	scanner *fakeScanner
	regions *fakeRegions
	serial  *fakeSerial
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{devices: &fakeDevices{}, scanner: &fakeScanner{}, regions: &fakeRegions{}, serial: &fakeSerial{}}
	s, err := New(Deps{Devices: f.devices, Scanner: f.scanner, Regions: f.regions, Serial: f.serial})
	if err != nil {
		t.Fatal(err)
	}
	f.srv = s.Handler()
	return f
}

func (f *fixture) get(target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func (f *fixture) post(target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

func mustContain(t *testing.T, rec *httptest.ResponseRecorder, code int, parts ...string) {
	t.Helper()
	if rec.Code != code {
		t.Errorf("status = %d, want %d\nbody: %s", rec.Code, code, rec.Body)
	}
	for _, p := range parts {
		if !strings.Contains(rec.Body.String(), p) {
			t.Errorf("body does not contain %q\nbody: %s", p, rec.Body)
		}
	}
}

func TestPage(t *testing.T) {
	rec := newFixture(t).get("/")
	mustContain(t, rec, http.StatusOK,
		"hx-get=\"/devices\"", "hx-post=\"/scan\"", "hx-post=\"/serial/send\"",
		`value="1010"`, `value="115200"`, "/static/htmx.min.js", "框选区域并识别")
	if strings.Contains(rec.Body.String(), "设备屏幕") || strings.Contains(rec.Body.String(), `name="source"`) {
		t.Error("the page must not offer a screenshot source")
	}
}

func TestStaticAssets(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/static/htmx.min.js", "/static/app.css"} {
		if rec := f.get(path); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("GET %s = %d (%d bytes)", path, rec.Code, rec.Body.Len())
		}
	}
	if rec := f.get("/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /nope = %d, want 404", rec.Code)
	}
}

func TestDevices(t *testing.T) {
	f := newFixture(t)
	f.devices.devices = []adb.Device{
		{Serial: "usb1", State: "unauthorized"},
		{Serial: "net1", State: "device", Model: "F68"},
	}

	t.Run("auto selects the only ready device and disables the others", func(t *testing.T) {
		rec := f.get("/devices")
		mustContain(t, rec, http.StatusOK, `value="net1" selected`, `value="usb1" disabled`)
	})

	t.Run("keeps the current selection", func(t *testing.T) {
		f.devices.devices = append(f.devices.devices, adb.Device{Serial: "net2", State: "device"})
		rec := f.get("/devices?serial=net2")
		mustContain(t, rec, http.StatusOK, `value="net2" selected`)
		if strings.Contains(rec.Body.String(), `value="net1" selected`) {
			t.Error("net1 must not be selected")
		}
	})

	t.Run("no selection with several ready devices", func(t *testing.T) {
		rec := f.get("/devices")
		mustContain(t, rec, http.StatusOK, "请选择设备")
	})

	t.Run("adb failure is shown", func(t *testing.T) {
		f.devices.listErr = errors.New("adb not found")
		mustContain(t, f.get("/devices"), http.StatusBadGateway, "adb not found")
	})
}

func TestScan(t *testing.T) {
	t.Run("recognise and auto send", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.res = scan.Result{Text: "SN-001", Source: "本机显示器 1"}

		rec := f.post("/scan", url.Values{"serial": {"net1"}, "auto_send": {"on"}})
		mustContain(t, rec, http.StatusOK, "识别成功", "SN-001", "已发送到 net1", "/scan/preview", `hx-swap-oob="afterbegin:#log"`)
		if f.scanner.scans != 1 {
			t.Errorf("scans = %d, want 1", f.scanner.scans)
		}
		if len(f.devices.sent) != 1 || f.devices.sent[0] != "net1|SN-001" {
			t.Errorf("sent = %v", f.devices.sent)
		}
	})

	t.Run("recognise only, manual send button", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.res = scan.Result{Text: "SN-002", Source: "x"}

		rec := f.post("/scan", url.Values{"serial": {"net1"}})
		mustContain(t, rec, http.StatusOK, `value="SN-002"`, `hx-post="/scan/send"`)
		if len(f.devices.sent) != 0 {
			t.Errorf("must not send without auto_send: %v", f.devices.sent)
		}
	})

	t.Run("no QR code in the area keeps the preview", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.err = qr.ErrNotFound
		mustContain(t, f.post("/scan", url.Values{}),
			http.StatusUnprocessableEntity, "选区内未识别到二维码", "/scan/preview")
	})

	t.Run("backing out of the selection is not an error", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.err = scan.ErrCancelled
		rec := f.post("/scan", url.Values{"auto_send": {"on"}, "serial": {"net1"}})
		mustContain(t, rec, http.StatusOK, scan.ErrCancelled.Error())
		if strings.Contains(rec.Body.String(), "/scan/preview") || len(f.devices.sent) != 0 {
			t.Error("a cancelled selection must show no preview and send nothing")
		}
	})

	t.Run("selection timeout", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.err = context.DeadlineExceeded
		mustContain(t, f.post("/scan", url.Values{}), http.StatusBadGateway, "框选超时")
	})

	t.Run("capture failure has no preview", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.err = errors.New("display gone")
		rec := f.post("/scan", url.Values{})
		mustContain(t, rec, http.StatusBadGateway, "display gone")
		if strings.Contains(rec.Body.String(), "/scan/preview") {
			t.Error("preview must not be shown")
		}
	})

	t.Run("auto send without a device reports the failure", func(t *testing.T) {
		f := newFixture(t)
		f.scanner.res = scan.Result{Text: "SN-003"}
		mustContain(t, f.post("/scan", url.Values{"auto_send": {"on"}}),
			http.StatusUnprocessableEntity, "识别成功,但发送失败", "请先选择设备", `value="SN-003"`)
	})
}

func TestScanSend(t *testing.T) {
	f := newFixture(t)

	mustContain(t, f.post("/scan/send", url.Values{"serial": {"net1"}, "text": {"edited"}}),
		http.StatusOK, "已发送到 net1: edited")
	if len(f.devices.sent) != 1 || f.devices.sent[0] != "net1|edited" {
		t.Errorf("sent = %v", f.devices.sent)
	}

	mustContain(t, f.post("/scan/send", url.Values{"text": {"x"}}), http.StatusUnprocessableEntity, "请先选择设备")
	mustContain(t, f.post("/scan/send", url.Values{"serial": {"net1"}}), http.StatusUnprocessableEntity, "没有可发送的内容")

	f.devices.sendErr = adb.ErrUnsupportedText
	mustContain(t, f.post("/scan/send", url.Values{"serial": {"net1"}, "text": {"中"}}), http.StatusUnprocessableEntity, "无法输入")

	f.devices.sendErr = errors.New("device offline")
	mustContain(t, f.post("/scan/send", url.Values{"serial": {"net1"}, "text": {"x"}}), http.StatusBadGateway, "device offline")
}

func TestScanPreview(t *testing.T) {
	rec := newFixture(t).get("/scan/preview")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.HasPrefix(rec.Body.String(), "\x89PNG") {
		t.Error("body is not a PNG")
	}
}

func TestSerialPorts(t *testing.T) {
	f := newFixture(t)
	f.serial.ports = []serialio.Port{{Name: "COM3", Description: "CH340"}}

	mustContain(t, f.get("/serial/ports"), http.StatusOK, `value="COM3" selected`, "CH340")

	f.serial.ports = []serialio.Port{{Name: "COM3"}, {Name: "COM4"}}
	mustContain(t, f.get("/serial/ports?port=COM4"), http.StatusOK, `value="COM4" selected`)
	mustContain(t, f.get("/serial/ports"), http.StatusOK, "请选择串口")

	f.serial.ports = nil
	mustContain(t, f.get("/serial/ports"), http.StatusOK, "未发现串口")
}

func TestSerialSend(t *testing.T) {
	valid := func() url.Values {
		return url.Values{"port": {"COM3"}, "baud": {"9600"}, "payload": {"1010"}, "encoding": {"text"}, "ending": {"crlf"}}
	}

	t.Run("sends the default signal", func(t *testing.T) {
		f := newFixture(t)
		mustContain(t, f.post("/serial/send", valid()), http.StatusOK, "COM3", "9600", "6 字节", "31 30 31 30 0D 0A")
		if f.serial.cfg != (serialio.Config{Port: "COM3", BaudRate: 9600}) || string(f.serial.data) != "1010\r\n" {
			t.Errorf("wrote %+v %q", f.serial.cfg, f.serial.data)
		}
	})

	t.Run("hex payload", func(t *testing.T) {
		f := newFixture(t)
		form := valid()
		form.Set("encoding", "hex")
		form.Set("payload", "0A")
		form.Set("ending", "none")
		mustContain(t, f.post("/serial/send", form), http.StatusOK, "1 字节", "0A")
	})

	t.Run("validation", func(t *testing.T) {
		tests := []struct {
			name   string
			mutate func(url.Values)
			want   string
		}{
			{"no port", func(v url.Values) { v.Del("port") }, "请先选择串口"},
			{"bad baud", func(v url.Values) { v.Set("baud", "fast") }, "波特率"},
			{"zero baud", func(v url.Values) { v.Set("baud", "0") }, "波特率"},
			{"bad hex", func(v url.Values) { v.Set("encoding", "hex"); v.Set("payload", "zz") }, "十六进制"},
			{"empty payload", func(v url.Values) { v.Set("payload", ""); v.Set("ending", "none") }, "为空"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				f := newFixture(t)
				form := valid()
				tt.mutate(form)
				mustContain(t, f.post("/serial/send", form), http.StatusUnprocessableEntity, tt.want)
				if f.serial.data != nil {
					t.Error("nothing must be written on invalid input")
				}
			})
		}
	})

	t.Run("write failure", func(t *testing.T) {
		f := newFixture(t)
		f.serial.writeEr = errors.New("access denied")
		mustContain(t, f.post("/serial/send", valid()), http.StatusBadGateway, "access denied")
	})
}

func TestStatusMessagesAreEscaped(t *testing.T) {
	f := newFixture(t)
	f.scanner.res = scan.Result{Text: `<script>alert(1)</script>`}
	rec := f.post("/scan", url.Values{})
	if strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
		t.Errorf("QR text was not escaped:\n%s", rec.Body)
	}
}

func TestRegionOverlay(t *testing.T) {
	f := newFixture(t)
	f.regions.hasShot = true

	t.Run("page", func(t *testing.T) {
		mustContain(t, f.get("/region?monitor=1"), http.StatusOK,
			`data-monitor="1"`, "/region/shot?monitor=1", "/static/region.js", "/static/region.css")
		if rec := f.get("/region?monitor=x"); rec.Code != http.StatusBadRequest {
			t.Errorf("bad monitor: status %d", rec.Code)
		}
	})

	t.Run("shot", func(t *testing.T) {
		rec := f.get("/region/shot?monitor=0")
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" ||
			!strings.HasPrefix(rec.Body.String(), "\x89PNG") {
			t.Errorf("status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		f.regions.hasShot = false
		if rec := f.get("/region/shot?monitor=0"); rec.Code != http.StatusNotFound {
			t.Errorf("without a session: status %d, want 404", rec.Code)
		}
	})

	t.Run("submit", func(t *testing.T) {
		rec := f.post("/region/submit", url.Values{"monitor": {"1"}, "x": {"10"}, "y": {"20"}, "w": {"300"}, "h": {"200"}})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if f.regions.monitors[0] != 1 || f.regions.submitted[0] != image.Rect(10, 20, 310, 220) {
			t.Errorf("submitted monitor %v area %v", f.regions.monitors, f.regions.submitted)
		}
	})

	t.Run("submit errors map to statuses", func(t *testing.T) {
		form := url.Values{"monitor": {"0"}, "x": {"0"}, "y": {"0"}, "w": {"5"}, "h": {"5"}}
		for _, tt := range []struct {
			err  error
			want int
		}{
			{overlay.ErrTooSmall, http.StatusUnprocessableEntity},
			{overlay.ErrNoSession, http.StatusConflict},
			{errors.New("显示器 9 不存在"), http.StatusBadRequest},
		} {
			f.regions.submitErr = tt.err
			if rec := f.post("/region/submit", form); rec.Code != tt.want {
				t.Errorf("%v: status %d, want %d", tt.err, rec.Code, tt.want)
			}
		}
		f.regions.submitErr = nil
		bad := url.Values{"monitor": {"0"}, "x": {"a"}, "y": {"0"}, "w": {"5"}, "h": {"5"}}
		if rec := f.post("/region/submit", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("non numeric: status %d, want 400", rec.Code)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		if rec := f.post("/region/cancel", url.Values{}); rec.Code != http.StatusNoContent || f.regions.cancelled != 1 {
			t.Errorf("status %d, cancelled %d", rec.Code, f.regions.cancelled)
		}
	})
}
