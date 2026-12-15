//go:build amd64 || arm64

package win32

// setWindowLongPtr is the name user32 has SetWindowLongPtr under: only 64-bit
// Windows exports one of that name.
const setWindowLongPtr = "SetWindowLongPtrW"
