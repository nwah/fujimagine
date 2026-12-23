// Package fake is a FujiNet's web server without a FujiNet, for tests.
package fake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type drive struct {
	Slot     int    `json:"slot"`
	Path     string `json:"path"`
	Mode     string `json:"mode"`
	HostSlot int    `json:"host_slot"`
}

// Device keeps what it is told.
type Device struct {
	NoSD bool

	mu      sync.Mutex
	Hosts   [8]string
	Drives  [8]drive
	Alt     string
	Enabled string
	files   map[string][]byte
}

func New() *Device { return &Device{Enabled: "1", files: map[string][]byte{}} }

func (d *Device) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
	n := 0
	if len(parts) > 1 {
		n, _ = strconv.Atoi(parts[1])
	}
	valid := n >= 1 && n <= 8
	switch {
	case r.URL.Path == "/api/v1/status":
		fmt.Fprint(w, `{"version":"v1.6-fake","api_version":2,"hostname":"fake"}`)
	case r.URL.Path == "/api/v1/hosts":
		type host struct {
			Slot int    `json:"slot"`
			Name string `json:"hostname"`
		}
		var all []host
		for i, name := range d.Hosts {
			all = append(all, host{i + 1, name})
		}
		json.NewEncoder(w).Encode(all)
	case parts[0] == "hosts" && valid:
		var in struct{ Hostname string }
		json.NewDecoder(r.Body).Decode(&in)
		d.Hosts[n-1] = in.Hostname
		fmt.Fprint(w, "{}")
	case parts[0] == "drives" && valid && len(parts) == 2:
		out := d.Drives[n-1]
		out.Slot = n
		json.NewEncoder(w).Encode(out)
	case parts[0] == "drives" && valid && parts[2] == "mount":
		json.NewDecoder(r.Body).Decode(&d.Drives[n-1])
		fmt.Fprint(w, "{}")
	case parts[0] == "drives" && valid && parts[2] == "eject":
		d.Drives[n-1] = drive{}
		fmt.Fprint(w, "{}")
	case r.URL.Path == "/config":
		if d.Alt = r.FormValue("alt_cfg"); d.Alt == "$" {
			d.Alt = ""
		}
		d.Enabled = r.FormValue("config_enable")
	case r.URL.Path == "/":
		fmt.Fprintf(w, `<input id="alt_cfg" value="%s"><script>current_config_enabled = "%s"</script>`, d.Alt, d.Enabled)
	case r.URL.Path == "/files/upload":
		if d.NoSD {
			fmt.Fprint(w, "No SD card")
			return
		}
		f, head, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		d.files["/"+head.Filename], _ = io.ReadAll(f)
		fmt.Fprint(w, "Uploaded "+head.Filename)
	case r.URL.Path == "/files/download":
		w.Write(d.files[r.FormValue("path")])
	default:
		http.NotFound(w, r)
	}
}
