package main

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestMediaImageAndText(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if sniffAttachment("Снимок.png", buf.Bytes(), true, false) != "image/png" {
		t.Fatal("valid avatar")
	}
	if sniffAttachment("Заметка.txt", []byte("Привет!"), false, false) != "text/plain" {
		t.Fatal("valid note")
	}
	if sniffAttachment("Заметка.txt", []byte("Привет!"), true, false) != "" {
		t.Fatal("note cannot be avatar")
	}
	if sniffAttachment("Снимок.jpg", buf.Bytes(), false, false) != "" {
		t.Fatal("format mismatch")
	}
	if sniffAttachment("Снимок.png", buf.Bytes(), false, true) != "" {
		t.Fatal("photo cannot be voice")
	}
}
func TestMediaForm(t *testing.T) {
	old := mediaLimit
	defer func() { mediaLimit = old }()
	mediaLimit = 1024
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	w, e := form.CreateFormFile("file", "Заметка.txt")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Write([]byte("Заметка")); e != nil {
		t.Fatal(e)
	}
	if e = form.WriteField("replyTo", "19"); e != nil {
		t.Fatal(e)
	}
	if e = form.Close(); e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	item, valid := receiveFile(rec, req, false)
	if !valid || item.mime != "text/plain" || req.FormValue("replyTo") != "19" || string(item.data) != "Заметка" {
		t.Fatalf("invalid multipart %d", rec.Code)
	}
}
