package win32

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/platform/desktop"
)

var (
	procPrintDlg      = comdlg32.NewProc("PrintDlgW")
	procGetDeviceCaps = gdi32.NewProc("GetDeviceCaps")
	procStartDoc      = gdi32.NewProc("StartDocW")
	procEndDoc        = gdi32.NewProc("EndDoc")
	procAbortDoc      = gdi32.NewProc("AbortDoc")
	procStartPage     = gdi32.NewProc("StartPage")
	procEndPage       = gdi32.NewProc("EndPage")
	procDeleteDC      = gdi32.NewProc("DeleteDC")
	procStretchDIBits = gdi32.NewProc("StretchDIBits")
	procSetStretch    = gdi32.NewProc("SetStretchBltMode")
)

// Flags of PRINTDLG, indexes of GetDeviceCaps, and GDI modes.
const (
	pdPageNums     = 0x00000002
	pdNoSelection  = 0x00000004
	pdReturnDC     = 0x00000100
	pdCopiesByMode = 0x00040000 // PD_USEDEVMODECOPIESANDCOLLATE

	capHorzRes        = 8
	capVertRes        = 10
	capLogPixelsX     = 88
	capLogPixelsY     = 90
	capPhysicalWidth  = 110
	capPhysicalHeight = 111
	capPhysicalLeft   = 112
	capPhysicalTop    = 113

	srcCopy  = 0x00cc0020
	halftone = 4
)

// printDlg is PRINTDLGW, as 64-bit Windows lays it out.
type printDlg struct {
	structSize          uint32
	owner               uintptr
	devMode, devNames   uintptr
	dc                  uintptr
	flags               uint32
	fromPage, toPage    uint16
	minPage, maxPage    uint16
	copies              uint16
	instance, custData  uintptr
	printHook, setup    uintptr
	printTmpl, setTmpl  uintptr
	hPrintTmpl, hSetups uintptr
}

type docInfo struct {
	size     int32
	name     *uint16
	output   *uint16
	dataType *uint16
	flags    uint32
}

// PrintPDF shows the common Print dialog for the PDF at path, which password
// opens if it is protected, and prints the pages chosen. It returns no error
// when the user cancels.
func PrintPDF(path string, password []byte) error {
	// A document of its own, as the one shown may close meanwhile.
	doc, err := gopdfrab.OpenWithPassword(path, password)
	if err != nil {
		return err
	}
	defer doc.Close()
	n, err := doc.Pages()
	if err != nil {
		return err
	}
	// The dialog runs a modal loop for windows of its own on this thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	last := uint16(min(n, 0xffff))
	pd := printDlg{flags: pdReturnDC | pdNoSelection | pdCopiesByMode, fromPage: 1, toPage: last, minPage: 1, maxPage: last, copies: 1}
	pd.structSize = uint32(unsafe.Sizeof(pd))
	r, _, _ := procPrintDlg.Call(uintptr(unsafe.Pointer(&pd)))
	defer procGlobalFree.Call(pd.devMode)
	defer procGlobalFree.Call(pd.devNames)
	if r == 0 {
		if code, _, _ := procCommDlgExtendErr.Call(); code != 0 {
			return fmt.Errorf("the print dialog failed (error %#x)", code)
		}
		return nil // cancelled
	}
	if pd.dc == 0 {
		return errors.New("the printer cannot be used")
	}
	defer procDeleteDC.Call(pd.dc)
	first, end := 0, n
	if pd.flags&pdPageNums != 0 {
		first, end = printRange(int(pd.fromPage), int(pd.toPage), n)
	}
	return printPages(pd.dc, doc, filepath.Base(path), "", first, end)
}

// readPaper reads the paper of the printer dc draws on.
func readPaper(dc uintptr) paper {
	get := func(index uintptr) int { v, _, _ := procGetDeviceCaps.Call(dc, index); return int(int32(v)) }
	corner := image.Pt(get(capPhysicalLeft), get(capPhysicalTop))
	return paper{
		sheet:     image.Pt(get(capPhysicalWidth), get(capPhysicalHeight)),
		printable: image.Rectangle{Min: corner, Max: corner.Add(image.Pt(get(capHorzRes), get(capVertRes)))},
		dpi:       image.Pt(get(capLogPixelsX), get(capLogPixelsY)),
	}
}

// printPages prints the pages [first, end) of doc on the printer dc draws on,
// as a job called name, written to the file output unless it is "".
func printPages(dc uintptr, doc *gopdfrab.Document, name, output string, first, end int) error {
	di := docInfo{name: utf16Ptr(name)}
	if output != "" {
		di.output = utf16Ptr(output)
	}
	di.size = int32(unsafe.Sizeof(di))
	if r, _, err := procStartDoc.Call(dc, uintptr(unsafe.Pointer(&di))); int32(r) <= 0 {
		return fmt.Errorf("the printer did not take the job: %w", err)
	}
	sheet := readPaper(dc)
	for i := first; i < end; i++ {
		if err := printPage(dc, doc, i, sheet); err != nil {
			procAbortDoc.Call(dc)
			return err
		}
	}
	if r, _, err := procEndDoc.Call(dc); int32(r) <= 0 {
		return fmt.Errorf("the printer did not finish the job: %w", err)
	}
	return nil
}

// printPage prints page i of doc on a sheet of its own.
func printPage(dc uintptr, doc *gopdfrab.Document, i int, sheet paper) error {
	p, err := doc.Page(i)
	if err != nil {
		return err
	}
	at, turned := sheet.place(p.Size())
	dpi := min(sheet.dpi.X, printDPI)
	img, err := p.Render(context.Background(), gopdfrab.RenderOptions{Scale: float64(dpi) / 72})
	if err != nil {
		return err
	}
	if turned {
		img = quarterTurn(img)
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	pix := make([]byte, 4*w*h)
	desktop.CopyBGRA(pix, 4*w, img)
	bmi := topDown(w, h)
	if r, _, err := procStartPage.Call(dc); int32(r) <= 0 {
		return fmt.Errorf("the printer did not take page %d: %w", i+1, err)
	}
	procSetStretch.Call(dc, halftone)
	procStretchDIBits.Call(dc, uintptr(at.Min.X), uintptr(at.Min.Y), uintptr(at.Dx()), uintptr(at.Dy()),
		0, 0, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bmi)), dibRGBColors, srcCopy)
	if r, _, err := procEndPage.Call(dc); int32(r) <= 0 {
		return fmt.Errorf("the printer did not print page %d: %w", i+1, err)
	}
	return nil
}
