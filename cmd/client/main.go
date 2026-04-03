package main

import (
	"context"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"ssl-pinning-lab/internal/marketdata"
	"ssl-pinning-lab/internal/pinning"
)

//go:embed pinned/server-a.pem
var pinnedPEM []byte

func main() {
	pinned, err := parseLeafCert(pinnedPEM)
	if err != nil {
		panic("зашитый сертификат: " + err.Error())
	}

	myApp := app.New()
	w := myApp.NewWindow("SSL Pinning — курсы валют (Frankfurter / ECB)")
	// Начальный размер и минимальные границы, чтобы интерфейс оставался читабельным,
	// но окно не было “зажато” фиксированными габаритами.
	w.Resize(fyne.NewSize(1050, 720))

	status := widget.NewLabel("Укажите URL и нажмите «Загрузить».")
	status.Wrapping = fyne.TextWrapWord

	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapWord

	urlEntry := widget.NewEntry()
	urlEntry.SetText("https://127.0.0.1:8443/stocks-data.json")
	urlEntry.SetPlaceHolder("https://хост:порт/stocks-data.json")

	vizHdr := widget.NewLabel("Визуализация: курсы валют (относительно максимального)")
	vizHdr.TextStyle = fyne.TextStyle{Bold: true}

	vizBox := container.NewVBox()

	doLoad := func() {
		status.SetText("Запрос…")
		out.SetText("")
		vizBox.Objects = nil
		vizBox.Refresh()
		rawURL := urlEntry.Text
		p, body, err := fetchPinned(context.Background(), rawURL, pinned)
		if err != nil {
			status.SetText("Ошибка: " + err.Error())
			return
		}

		// Небольшая, но полезная визуализация: бары по валютам (relative к максимуму).
		vizHdr.SetText(fmt.Sprintf(
			"Визуализация: курсы относительно максимального (base=%s, %s)",
			p.Base,
			p.FetchedAt.UTC().Format("2006-01-02 15:04:05 UTC"),
		))

		maxRate := 0.0
		for _, v := range p.Rates {
			if v > maxRate {
				maxRate = v
			}
		}

		currencies := make([]string, 0, len(p.Rates))
		for k := range p.Rates {
			currencies = append(currencies, k)
		}
		sort.Strings(currencies)

		for _, cur := range currencies {
			rate := p.Rates[cur]
			rel := 0.0
			if maxRate > 0 {
				rel = rate / maxRate
			}

			bar := widget.NewProgressBar()
			bar.SetValue(rel)

			curLbl := widget.NewLabel(cur)
			valLbl := widget.NewLabel(fmt.Sprintf("%.4f", rate))

			row := container.NewHBox(
				container.NewPadded(curLbl),
				bar,
				container.NewPadded(valLbl),
			)
			vizBox.Add(row)
		}
		vizBox.Refresh()

		status.SetText("Данные получены, pinning пройден.")
		out.SetText(body)
		out.CursorRow = 0
	}

	loadBtn := widget.NewButton("Загрузить", doLoad)
	urlEntry.OnSubmitted = func(_ string) { doLoad() }

	urlHdr := widget.NewLabel("Адрес HTTPS (эндпоинт задания: /stocks-data.json)")
	urlHdr.TextStyle = fyne.TextStyle{Bold: true}

	outHdr := widget.NewLabel("Ответ сервера")
	outHdr.TextStyle = fyne.TextStyle{Bold: true}

	top := container.NewVBox(
		urlHdr,
		urlEntry,
		loadBtn,
		widget.NewSeparator(),
		status,
	)

	// Чтобы “Ответ сервера” занимал максимальную высоту в правой части,
	// вынесем заголовок в верхнюю область Border-контейнера,
	// а центр отдадим скролл-контейнеру.
	vizPanel := container.NewBorder(
		vizHdr,
		nil,
		nil,
		nil,
		container.NewPadded(vizBox),
	)
	jsonPanel := container.NewBorder(
		outHdr,
		nil,
		nil,
		nil,
		container.NewPadded(container.NewScroll(out)),
	)

	split := container.NewHSplit(vizPanel, jsonPanel)
	split.SetOffset(0.35) // слева остаётся визуализация, справа — JSON

	// То же самое для верхней панели: “top” сверху, а split — в центре и растягивается по высоте.
	content := container.NewBorder(
		container.NewPadded(top),
		nil,
		nil,
		nil,
		split,
	)
	w.SetContent(content)
	w.ShowAndRun()
}

func parseLeafCert(pemBytes []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("ожидается PEM CERTIFICATE")
	}
	return x509.ParseCertificate(block.Bytes)
}

func fetchPinned(ctx context.Context, rawURL string, pinned *x509.Certificate) (*marketdata.Payload, string, error) {
	tr := &http.Transport{TLSClientConfig: pinning.TLSConfig(pinned)}
	hc := &http.Client{Transport: tr, Timeout: 30 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s: %s", res.Status, string(b))
	}
	var p marketdata.Payload
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, "", fmt.Errorf("JSON: %w — тело: %s", err, truncate(string(b), 200))
	}
	pretty, err := json.MarshalIndent(&p, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return &p, string(pretty), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
