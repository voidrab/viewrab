//go:build 386 || arm

package win32

// setWindowLongPtr is the name user32 has SetWindowLongPtr under: only 64-bit
// Windows exports one of that name.
const setWindowLongPtr = "SetWindowLongW"
