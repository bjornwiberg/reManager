//go:build remarkable

package httputil

import (
	"fmt"
	"runtime"
)

// InitProduct is Init under another product name: veManager on the tablet sends its own User-Agent, not reManager's.
func InitProduct(product, version string) {
	userAgent = fmt.Sprintf("%s/%s (%s/%s)", product, version, runtime.GOOS, runtime.GOARCH)
}
