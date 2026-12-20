package fetch

import (
	"net/http"
	"strconv"
	"testing"
)

func TestPyPIPackageWithoutProjectHistory(t *testing.T) {
	const name, version = "mcp-server-fetch", "2025.1.17"
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			rt := newReplay(t)
			rt.Add(pypiDocURL(name, ""), status, nil)
			c := clientFor(t, rt, Options{Lookups: false, Version: "dev"})
			got, err := c.PyPIPackage(ctxBG, UserCheck, name, version)
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != name || got.Version != version || len(got.Files) != 2 {
				t.Errorf("release facts changed: %+v", got)
			}
			eqTime(t, "uploaded", got.Uploaded, "2025-01-17T10:17:03.148291Z")
			if got.PreviousVersion != "" || got.PreviousUploaded != nil {
				t.Errorf("unexpected history: %q / %v", got.PreviousVersion, got.PreviousUploaded)
			}
			if requests := rt.Seen(); len(requests) != 2 || requests[1].URL.String() != pypiDocURL(name, "") {
				t.Errorf("requests: %v", requests)
			}
		})
	}
}
