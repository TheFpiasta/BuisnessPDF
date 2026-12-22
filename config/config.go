package config

import (
	"runtime"
	"time"
)

var Server = server{
	ListenAddress:        ":10000",
	ReadHeaderTimeout:    10 * time.Second,
	ReadTimeout:          30 * time.Second,
	WriteTimeout:         60 * time.Second,
	IdleTimeout:          120 * time.Second,
	OpenBrowserOnStartup: false,
}

var Request = request{
	MaxBodyBytes: 1 << 20,
}

var Queue = queue{
	Workers: runtime.NumCPU(),
	Size:    100,
}

var Pdf = pdf{
	FontDirectory:     "fonts",
	ShowDebugFrames:   false,
	RepeatTableHeader: false,
	ContentTextSize:   10,
}

var Logo = logo{
	AllowedURLPatterns: []string{},
	DownloadTimeout:    10 * time.Second,
	MaxBytes:           5 << 20,
}

var Logging = logging{
	Level:     0,
	Directory: "",
}
