// Command fake-fujinet answers like a FujiNet's web page, to try the setup
// screens without one: fake-fujinet ADDRESS [nosd] [full]
package main

import (
	"log"
	"net/http"
	"os"
	"slices"

	"fujimagine/internal/fujinet/fake"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: fake-fujinet ADDRESS [nosd] [full]")
	}
	d := fake.New()
	d.NoSD = slices.Contains(os.Args, "nosd")
	d.Hosts[0] = "SD"
	if slices.Contains(os.Args, "full") {
		for i := range d.Hosts {
			d.Hosts[i] = "tnfs" + string(rune('1'+i)) + ".example"
		}
	}
	log.Fatal(http.ListenAndServe(os.Args[1], d))
}
