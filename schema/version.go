package schema

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrNoVersion means the exe has no VS_FIXEDFILEINFO version resource.
var ErrNoVersion = errors.New("schema: no file version resource found")

// FileVersion reads the PE FileVersion (e.g. "4.10.201.48085") from an exe
// image by locating the VS_FIXEDFILEINFO structure. It matches the
// "FileVersion:" line the game writes to Game.log and is used as the build id.
func FileVersion(exe []byte) (string, error) {
	sig := []byte{0xBD, 0x04, 0xEF, 0xFE} // 0xFEEF04BD little-endian
	for off := 0; ; {
		i := bytes.Index(exe[off:], sig)
		if i < 0 {
			return "", ErrNoVersion
		}
		p := off + i
		off = p + 1
		if p+16 > len(exe) {
			return "", ErrNoVersion
		}
		if binary.LittleEndian.Uint32(exe[p+4:]) != 0x00010000 { // dwStrucVersion
			continue
		}
		ms := binary.LittleEndian.Uint32(exe[p+8:])
		ls := binary.LittleEndian.Uint32(exe[p+12:])
		return fmt.Sprintf("%d.%d.%d.%d", ms>>16, ms&0xffff, ls>>16, ls&0xffff), nil
	}
}
