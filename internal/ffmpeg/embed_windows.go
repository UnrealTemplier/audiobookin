//go:build windows

package ffmpeg

import _ "embed"

//go:embed bin/ffmpeg_windows_amd64.exe.gz
var embeddedFFmpeg []byte
