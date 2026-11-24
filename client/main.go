package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modComdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW  = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW   = modUser32.NewProc("DefWindowProcW")
	procGetMessageW      = modUser32.NewProc("GetMessageW")
	procTranslateMessage = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage  = modUser32.NewProc("PostQuitMessage")
	procShowWindow       = modUser32.NewProc("ShowWindow")
	procUpdateWindow     = modUser32.NewProc("UpdateWindow")
	procSetWindowTextW   = modUser32.NewProc("SetWindowTextW")
	procGetWindowTextW   = modUser32.NewProc("GetWindowTextW")
	procInvalidateRect   = modUser32.NewProc("InvalidateRect")
	procBeginPaint       = modUser32.NewProc("BeginPaint")
	procEndPaint         = modUser32.NewProc("EndPaint")
	procSendMessageW     = modUser32.NewProc("SendMessageW")
	procFillRect         = modUser32.NewProc("FillRect")
	procCreateSolidBrush = modGdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")
	procSelectObject     = modGdi32.NewProc("SelectObject")
	procCreateFontW      = modGdi32.NewProc("CreateFontW")
	procSetTextColor     = modGdi32.NewProc("SetTextColor")
	procSetBkMode        = modGdi32.NewProc("SetBkMode")

	procGetOpenFileNameW = modComdlg32.NewProc("GetOpenFileNameW")
	procGetModuleHandleW = modKernel32.NewProc("GetModuleHandleW")
)

const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_VISIBLE          = 0x10000000
	WS_CHILD            = 0x40000000
	WS_BORDER           = 0x00800000
	ES_MULTILINE        = 0x0004
	ES_AUTOVSCROLL      = 0x0040
	ES_READONLY         = 0x0800
	WS_VSCROLL          = 0x00200000
	BS_PUSHBUTTON       = 0x00000000

	WM_DESTROY = 0x0002
	WM_PAINT   = 0x000F
	WM_COMMAND = 0x0111
	WM_TIMER   = 0x0113

	SW_SHOW = 5
	COLOR_WINDOW = 5
)

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type POINT struct {
	X int32
	Y int32
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type OPENFILENAMEW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
}

type RecognitionResult struct {
	Status        string   `json:"status"`
	AnswerLetter  string   `json:"answer_letter"`
	QuestionText  string   `json:"question_text"`
	Options       []string `json:"options"`
	Explanation   string   `json:"explanation"`
	ColorHint     string   `json:"color_hint"`
}

var (
	hwndMain       uintptr
	hwndSelectBtn  uintptr
	hwndSendBtn    uintptr
	hwndPathEdit   uintptr
	hwndResultEdit uintptr
	hwndStatusEdit uintptr

	selectedFilePath string
	currentAnswer    string = "NONE"
	currentColorRGB  uint32 = 0x808080 // Gray
	defaultApiUrl    string = "https://193.182.128.202.sslip.io/quiz-recognizer/api/recognize"
	healthUrl        string = "https://193.182.128.202.sslip.io/quiz-recognizer/api/health"

	httpClient = &http.Client{
		Timeout: 45 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: false},
		},
	}
)

func utf16Ptr(s string) *uint16 {
	u := syscall.StringToUTF16(s)
	return &u[0]
}

func updateStatus(msg string) {
	procSetWindowTextW.Call(hwndStatusEdit, uintptr(unsafe.Pointer(utf16Ptr(msg))))
}

func updateResult(msg string) {
	procSetWindowTextW.Call(hwndResultEdit, uintptr(unsafe.Pointer(utf16Ptr(msg))))
}

func setIndicatorColor(letter string) {
	currentAnswer = letter
	switch strings.ToUpper(letter) {
	case "A":
		// Green: RGB(0, 200, 0) -> 0x00C800 in BGR (Windows COLORREF is 0x00BBGGRR)
		currentColorRGB = 0x0000C800
	case "B":
		// Red: RGB(220, 20, 20) -> 0x001414DC
		currentColorRGB = 0x001414DC
	case "C":
		// Blue: RGB(20, 100, 240) -> 0x00F06414
		currentColorRGB = 0x00F06414
	case "D":
		// Yellow: RGB(240, 210, 20) -> 0x0014D2F0
		currentColorRGB = 0x0014D2F0
	default:
		// Gray: 0x808080
		currentColorRGB = 0x00808080
	}
	// Request redraw of indicator area
	rect := RECT{Left: 470, Top: 20, Right: 570, Bottom: 120}
	procInvalidateRect.Call(hwndMain, uintptr(unsafe.Pointer(&rect)), 1)
}

func selectFileDialog(owner uintptr) string {
	var fileBuf [260]uint16
	filter := "Images (*.jpg;*.jpeg;*.png;*.webp)\x00*.jpg;*.jpeg;*.png;*.webp\x00All Files (*.*)\x00*.*\x00\x00"

	ofn := OPENFILENAMEW{
		LStructSize: uint32(unsafe.Sizeof(OPENFILENAMEW{})),
		HwndOwner:   owner,
		LpstrFilter: utf16Ptr(filter),
		LpstrFile:   &fileBuf[0],
		NMaxFile:    uint32(len(fileBuf)),
		Flags:       0x00080000 | 0x00001000, // OFN_EXPLORER | OFN_FILEMUSTEXIST
	}

	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret != 0 {
		return syscall.UTF16ToString(fileBuf[:])
	}
	return ""
}

func checkServerHealth() bool {
	resp, err := httpClient.Get(healthUrl)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func uploadAndRecognize(filePath string) {
	updateStatus("Проверка соединения с сервером...")
	setIndicatorColor("NONE")

	// Retry loop / auto-reconnect
	connected := false
	for attempts := 1; attempts <= 3; attempts++ {
		if checkServerHealth() {
			connected = true
			break
		}
		updateStatus(fmt.Sprintf("Восстановление соединения (попытка %d/3)...", attempts))
		time.Sleep(1500 * time.Millisecond)
	}

	if !connected {
		updateStatus("Ошибка: сервер недоступен. Проверьте интернет.")
		updateResult("Не удалось связаться с сервером. Повторите попытку позже.")
		setIndicatorColor("NONE")
		return
	}

	updateStatus("Отправка изображения на анализ...")

	file, err := os.Open(filePath)
	if err != nil {
		updateStatus("Ошибка открытия файла")
		return
	}
	defer file.Close()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		updateStatus("Ошибка создания формы")
		return
	}
	_, err = io.Copy(part, file)
	if err != nil {
		updateStatus("Ошибка чтения файла")
		return
	}
	writer.Close()

	req, err := http.NewRequest("POST", defaultApiUrl, body)
	if err != nil {
		updateStatus("Ошибка составления запроса")
		return
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := httpClient.Do(req)
	if err != nil {
		updateStatus("Ошибка передачи данных")
		updateResult(fmt.Sprintf("Сетевая ошибка: %v", err))
		setIndicatorColor("NONE")
		return
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		updateStatus("Ошибка ответа сервера")
		return
	}

	if resp.StatusCode != http.StatusOK {
		updateStatus(fmt.Sprintf("Ошибка сервера HTTP %d", resp.StatusCode))
		updateResult(string(respBytes))
		setIndicatorColor("NONE")
		return
	}

	var res RecognitionResult
	err = json.Unmarshal(respBytes, &res)
	if err != nil {
		updateStatus("Ошибка обработки JSON ответа")
		updateResult(string(respBytes))
		return
	}

	updateStatus("Анализ успешно завершён!")
	setIndicatorColor(res.AnswerLetter)

	resultText := fmt.Sprintf(
		"ОТВЕТ: [%s]\r\n"+
			"Цвет индикатора: %s\r\n\r\n"+
			"Вопрос:\r\n%s\r\n\r\n"+
			"Варианты ответов:\r\n%s\r\n\r\n"+
			"Обоснование:\r\n%s",
		res.AnswerLetter,
		res.ColorHint,
		res.QuestionText,
		strings.Join(res.Options, "\r\n"),
		res.Explanation,
	)
	updateResult(resultText)
}

func wndProc(hwnd uintptr, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	switch msg {
	case WM_COMMAND:
		id := int32(wParam & 0xFFFF)
		if id == 1001 { // Select file
			path := selectFileDialog(hwnd)
			if path != "" {
				selectedFilePath = path
				procSetWindowTextW.Call(hwndPathEdit, uintptr(unsafe.Pointer(utf16Ptr(path))))
				updateStatus("Файл выбран. Нажмите 'Отправить на анализ'.")
			}
		} else if id == 1002 { // Upload & Analyze
			if selectedFilePath == "" {
				updateStatus("Сначала выберите файл изображения!")
				return 0
			}
			go uploadAndRecognize(selectedFilePath)
		}
		return 0

	case WM_PAINT:
		var ps PAINTSTRUCT
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

		// Draw Indicator Box (470, 20) to (570, 120)
		hbrush, _, _ := procCreateSolidBrush.Call(uintptr(currentColorRGB))
		rect := RECT{Left: 470, Top: 20, Right: 570, Bottom: 120}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), hbrush)
		procDeleteObject.Call(hbrush)

		// Draw Indicator text inside box
		procSetBkMode.Call(hdc, 1) // TRANSPARENT
		procSetTextColor.Call(hdc, 0x00FFFFFF) // White text
		label := fmt.Sprintf("ОТВЕТ\n%s", currentAnswer)
		textRect := RECT{Left: 470, Top: 40, Right: 570, Bottom: 100}
		uText := syscall.StringToUTF16(label)
		modUser32.NewProc("DrawTextW").Call(
			hdc,
			uintptr(unsafe.Pointer(&uText[0])),
			uintptr(len(uText)-1),
			uintptr(unsafe.Pointer(&textRect)),
			0x00000001|0x00000004, // DT_CENTER | DT_VCENTER
		)

		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case WM_DESTROY:
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func main() {
	runtime.LockOSThread()

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	className := utf16Ptr("QuizRecognizerWindowClass")

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInstance,
		LpszClassName: className,
		HbrBackground: uintptr(COLOR_WINDOW + 1),
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title := utf16Ptr("Распознавание тестовых вопросов v1.0 [Тестовый стенд]")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		WS_OVERLAPPEDWINDOW|WS_VISIBLE,
		100, 100, 600, 480,
		0, 0, hInstance, 0,
	)
	hwndMain = hwnd

	// File Selection Button
	btnText := utf16Ptr("Выбрать вопрос (изображение)...")
	btnClass := utf16Ptr("BUTTON")
	hwndSelectBtn, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(btnText)),
		WS_CHILD|WS_VISIBLE|BS_PUSHBUTTON,
		20, 20, 220, 32,
		hwndMain, uintptr(1001), hInstance, 0,
	)

	// Send Button
	sendText := utf16Ptr("Отправить на анализ (AI)")
	hwndSendBtn, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(sendText)),
		WS_CHILD|WS_VISIBLE|BS_PUSHBUTTON,
		250, 20, 200, 32,
		hwndMain, uintptr(1002), hInstance, 0,
	)

	// Path Edit Field
	editClass := utf16Ptr("EDIT")
	hwndPathEdit, _, _ = procCreateWindowExW.Call(
		0x00000200, // WS_EX_CLIENTEDGE
		uintptr(unsafe.Pointer(editClass)),
		uintptr(unsafe.Pointer(utf16Ptr("Файл не выбран"))),
		WS_CHILD|WS_VISIBLE|WS_BORDER|ES_READONLY,
		20, 60, 430, 26,
		hwndMain, 0, hInstance, 0,
	)

	// Status line
	hwndStatusEdit, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editClass)),
		uintptr(unsafe.Pointer(utf16Ptr("Готов к работе. Выберите файл вопроса."))),
		WS_CHILD|WS_VISIBLE|ES_READONLY,
		20, 95, 430, 20,
		hwndMain, 0, hInstance, 0,
	)

	// Result Multiline Box
	hwndResultEdit, _, _ = procCreateWindowExW.Call(
		0x00000200,
		uintptr(unsafe.Pointer(editClass)),
		uintptr(unsafe.Pointer(utf16Ptr("Здесь появится распознанный вопрос, верный ответ и пояснение."))),
		WS_CHILD|WS_VISIBLE|WS_BORDER|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY,
		20, 130, 545, 300,
		hwndMain, 0, hInstance, 0,
	)

	procShowWindow.Call(hwndMain, SW_SHOW)
	procUpdateWindow.Call(hwndMain)

	var msg MSG
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
