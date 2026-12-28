module panes

go 1.26.0

require (
	github.com/UserExistsError/conpty v0.1.4
	github.com/jchv/go-webview2 v0.0.0
	golang.org/x/sys v0.30.0
)

require github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect

replace (
	github.com/UserExistsError/conpty => ./third/conpty
	github.com/jchv/go-webview2 => ./third/go-webview2
	github.com/jchv/go-winloader => ./third/go-winloader
	golang.org/x/sys => ./third/sys
)
