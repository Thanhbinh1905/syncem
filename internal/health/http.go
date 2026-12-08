package health

import "net/http"

func Handler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Syncem-Version", version)
		_, _ = w.Write([]byte("ok\n"))
	}
}
