// Package fujinet talks to a FujiNet's web server: the REST API for host and
// drive slots, and the web UI's own forms for what the API does not cover.
package fujinet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// HostSlots is the number of host slots.
	HostSlots = 8
	// MaxHostName is the longest name a host slot holds.
	MaxHostName = 31
	// minAPI is the first API whose mounts act on the live slots.
	minAPI = 2
)

var (
	// ErrPassword means the FujiNet has a device password and the one given
	// is missing or wrong.
	ErrPassword = errors.New("this FujiNet needs its device password")
	// ErrNoSD means there is no SD card to store a file on.
	ErrNoSD = errors.New("the FujiNet has no SD card")
	// ErrOldFirmware means the firmware lacks the REST API Fujimagine needs.
	ErrOldFirmware = errors.New("the FujiNet firmware is too old: Fujimagine needs a version newer than v1.6.1")
)

// Client is one FujiNet.
type Client struct {
	Base string // e.g. "http://fujinet.local"
	http *http.Client
}

// Status is the part of /api/v1/status Fujimagine uses.
type Status struct {
	Version    string `json:"version"`
	IP         string `json:"ip"`
	Hostname   string `json:"hostname"`
	APIVersion int    `json:"api_version"`
}

// Host is a host slot; Slot counts from 1.
type Host struct {
	Slot int    `json:"slot"`
	Name string `json:"hostname"`
}

// Drive is a drive slot; Slot counts from 1 but HostSlot, as in the API,
// from 0.
type Drive struct {
	Slot     int    `json:"slot"`
	Path     string `json:"path"`
	Mode     string `json:"mode"`
	HostSlot int    `json:"host_slot"`
	Host     string `json:"host"`
	Mounted  bool   `json:"mounted"`
}

// New returns a client for addr: a host name, host:port or URL.
func New(addr string) *Client {
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	jar, _ := cookiejar.New(nil)
	return &Client{
		Base: strings.TrimRight(addr, "/"),
		http: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Find returns the first FujiNet that answers at one of addrs. All are tried
// at once, but an earlier one wins over a later one.
func Find(ctx context.Context, addrs []string) (*Client, Status, error) {
	type result struct {
		c   *Client
		st  Status
		err error
	}
	results := make([]chan result, len(addrs))
	for i, a := range addrs {
		results[i] = make(chan result, 1)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			c := New(a)
			st, err := c.Status(ctx)
			results[i] <- result{c, st, err}
		}()
	}
	var old error
	for _, ch := range results {
		r := <-ch
		if r.err == nil || errors.Is(r.err, ErrPassword) {
			return r.c, r.st, r.err
		}
		if errors.Is(r.err, ErrOldFirmware) {
			old = r.err
		}
	}
	if old != nil {
		return nil, Status{}, old
	}
	return nil, Status{}, fmt.Errorf("no FujiNet answered at %s", strings.Join(addrs, ", "))
}

func (c *Client) do(ctx context.Context, method, path, ctype string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("could not reach the FujiNet: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("reading from the FujiNet: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized ||
		strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		return resp.StatusCode, data, ErrPassword
	}
	return resp.StatusCode, data, nil
}

func (c *Client) api(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	var ctype string
	if in != nil {
		body, _ = json.Marshal(in)
		ctype = "application/json"
	}
	code, data, err := c.do(ctx, method, "/api/v1"+path, ctype, body)
	if err != nil {
		return err
	}
	if code >= 400 {
		var e struct{ Error string }
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return fmt.Errorf("FujiNet: %s", e.Error)
		}
		return fmt.Errorf("FujiNet answered %d to %s", code, path)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected answer from the FujiNet to %s: %w", path, err)
	}
	return nil
}

// Status reads the device status and checks that the firmware is new enough.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var st Status
	code, data, err := c.do(ctx, "GET", "/api/v1/status", "", nil)
	if err != nil {
		return st, err
	}
	if code == http.StatusNotFound {
		return st, ErrOldFirmware
	}
	if code != http.StatusOK || json.Unmarshal(data, &st) != nil || st.Version == "" {
		return st, fmt.Errorf("%s does not look like a FujiNet", c.Base)
	}
	if st.APIVersion < minAPI {
		return st, ErrOldFirmware
	}
	return st, nil
}

// Login opens a session with the device password.
func (c *Client) Login(ctx context.Context, password string) error {
	form := url.Values{"password": {password}, "next": {"/"}}
	code, _, err := c.do(ctx, "POST", "/login", "application/x-www-form-urlencoded",
		[]byte(form.Encode()))
	if err != nil {
		return err
	}
	if code >= 400 {
		return fmt.Errorf("FujiNet answered %d to the login", code)
	}
	return nil
}

// Hosts lists the host slots.
func (c *Client) Hosts(ctx context.Context) ([]Host, error) {
	var hosts []Host
	return hosts, c.api(ctx, "GET", "/hosts", nil, &hosts)
}

// SetHost points host slot slot (from 1) at a TNFS server; "" empties it.
func (c *Client) SetHost(ctx context.Context, slot int, name string) error {
	if len(name) > MaxHostName {
		return fmt.Errorf("host name %q is longer than %d characters", name, MaxHostName)
	}
	return c.api(ctx, "POST", fmt.Sprintf("/hosts/%d", slot),
		map[string]string{"hostname": name, "type": "TNFS"}, nil)
}

// GetDrive reads drive slot n (from 1).
func (c *Client) GetDrive(ctx context.Context, n int) (Drive, error) {
	var d Drive
	return d, c.api(ctx, "GET", fmt.Sprintf("/drives/%d", n), nil, &d)
}

// Mount mounts path from host slot hostSlot (from 1) on drive n (from 1).
func (c *Client) Mount(ctx context.Context, n, hostSlot int, path, mode string) error {
	return c.api(ctx, "POST", fmt.Sprintf("/drives/%d/mount", n),
		map[string]any{"path": path, "host_slot": hostSlot - 1, "mode": mode}, nil)
}

// Eject empties drive n (from 1).
func (c *Client) Eject(ctx context.Context, n int) error {
	return c.api(ctx, "POST", fmt.Sprintf("/drives/%d/eject", n), nil, nil)
}

// Upload stores a file in the SD card's root and reads it back to check it,
// because the FujiNet answers 200 to failed uploads too.
func (c *Client) Upload(ctx context.Context, name string, data []byte) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return err
	}
	part.Write(data)
	w.Close()
	code, page, err := c.do(ctx, "POST", "/files/upload?path=%2F", w.FormDataContentType(), body.Bytes())
	switch {
	case err != nil:
		return err
	case bytes.Contains(page, []byte("No SD card")):
		return ErrNoSD
	case code != http.StatusOK || !bytes.Contains(page, []byte("Uploaded ")):
		return fmt.Errorf("the FujiNet did not accept the upload (status %d)", code)
	}
	if same, err := c.has(ctx, name, data); err != nil {
		return err
	} else if !same {
		return errors.New("the file on the FujiNet's SD card does not match what was uploaded")
	}
	return nil
}

// has tells whether the file name on the SD card holds data.
func (c *Client) has(ctx context.Context, name string, data []byte) (bool, error) {
	code, back, err := c.do(ctx, "GET", "/files/download?path="+url.QueryEscape("/"+name), "", nil)
	return err == nil && code == http.StatusOK && bytes.Equal(back, data), err
}

// Update uploads the file unless the SD card has it already.
func (c *Client) Update(ctx context.Context, name string, data []byte) (changed bool, err error) {
	if same, err := c.has(ctx, name, data); same || err != nil {
		return false, err
	}
	return true, c.Upload(ctx, name, data)
}

// BootConfig is how the FujiNet boots.
type BootConfig struct {
	AltConfig     string // CONFIG replacement on the SD card, "" for none
	ConfigEnabled bool   // boot CONFIG rather than the mounted disks
}

var (
	altRE     = regexp.MustCompile(`id="alt_cfg"\s+value="([^"]*)"`)
	enabledRE = regexp.MustCompile(`current_config_enabled\s*=\s*"(\d)"`)
)

// GetBootConfig reads the boot settings. The REST API has no call for them, so
// they come from the settings page.
func (c *Client) GetBootConfig(ctx context.Context) (BootConfig, error) {
	code, page, err := c.do(ctx, "GET", "/", "", nil)
	if err != nil {
		return BootConfig{}, err
	}
	alt, enabled := altRE.FindSubmatch(page), enabledRE.FindSubmatch(page)
	if code != http.StatusOK || alt == nil || enabled == nil {
		return BootConfig{}, errors.New("could not read the boot settings from the FujiNet's web page")
	}
	return BootConfig{html.UnescapeString(string(alt[1])), string(enabled[1]) == "1"}, nil
}

// SetBootConfig stores the boot settings and checks that they took.
func (c *Client) SetBootConfig(ctx context.Context, b BootConfig) error {
	alt, enabled := b.AltConfig, "0"
	if alt == "" {
		alt = "$" // the firmware's word for "none"
	}
	if b.ConfigEnabled {
		enabled = "1"
	}
	form := url.Values{"alt_cfg": {alt}, "config_enable": {enabled}}
	code, _, err := c.do(ctx, "POST", "/config", "application/x-www-form-urlencoded",
		[]byte(form.Encode()))
	if err != nil {
		return err
	}
	if code >= 400 {
		return fmt.Errorf("FujiNet answered %d to the settings", code)
	}
	got, err := c.GetBootConfig(ctx)
	if err != nil {
		return err
	}
	if got != b {
		return fmt.Errorf("the FujiNet did not keep the boot settings (has %+v, want %+v)", got, b)
	}
	return nil
}

// Addrs resolves the FujiNet's IPv4 addresses.
func (c *Client) Addrs(ctx context.Context) ([]netip.Addr, error) {
	u, err := url.Parse(c.Base)
	if err != nil {
		return nil, err
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Hostname())
	for i := range addrs {
		addrs[i] = addrs[i].Unmap()
	}
	return addrs, err
}

// LocalAddr is this computer's address as seen from the FujiNet at addr.
func LocalAddr(addr netip.Addr) (netip.Addr, error) {
	// Connecting a UDP socket sends nothing; it only picks the route.
	c, err := net.Dial("udp4", netip.AddrPortFrom(addr, 9).String())
	if err != nil {
		return netip.Addr{}, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap(), nil
}
