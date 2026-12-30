//go:build linux

package ffmpeg

import _ "embed"

//go:embed bin/ffmpeg_linux_amd64.gz
var embeddedFFmpeg []byte
