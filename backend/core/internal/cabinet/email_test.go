package cabinet

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestConfirmationEmailMIME(t *testing.T) {
	for _, name := range []string{"Анна", "", "<img src=x onerror=alert(1)>"} {
		data, err := confirmationEmail("demo@example.test", "owner@example.test", "012345", name)
		if err != nil {
			t.Fatal(err)
		}
		message, err := mail.ReadMessage(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
		if err != nil || subject != "Код подтверждения — Ботконструктор" {
			t.Fatal(subject, err)
		}
		kind, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
		if err != nil || kind != "multipart/related" {
			t.Fatal(kind, err)
		}
		parts := multipart.NewReader(message.Body, params["boundary"])
		alternative, err := parts.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		kind, params, err = mime.ParseMediaType(alternative.Header.Get("Content-Type"))
		if err != nil || kind != "multipart/alternative" {
			t.Fatal(kind, err)
		}
		versions := multipart.NewReader(alternative, params["boundary"])
		plain, err := versions.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(plain)
		if err != nil {
			t.Fatal(err)
		}
		htmlPart, err := versions.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		html, err := io.ReadAll(htmlPart)
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range []string{string(text), string(html)} {
			if !strings.Contains(body, "012345") || !strings.Contains(body, "10 минут") {
				t.Fatal("missing code or validity")
			}
		}
		if name == "Анна" && !strings.Contains(string(html), "Здравствуйте, Анна!") {
			t.Fatal("missing name")
		}
		if name == "" && !strings.Contains(string(html), "Здравствуйте!") {
			t.Fatal("missing generic greeting")
		}
		if strings.Contains(string(html), "<img src=x") {
			t.Fatal("name was not escaped")
		}
		if !strings.Contains(string(html), "cid:logo@botconstructor") || strings.Contains(string(html), "src=\"http") {
			t.Fatal("logo must be embedded")
		}
		logo, err := parts.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if logo.Header.Get("Content-ID") != "<logo@botconstructor>" {
			t.Fatal("wrong CID")
		}
		png, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, logo))
		if err != nil || !bytes.Equal(png, emailLogo) {
			t.Fatal("invalid PNG", err)
		}
		if _, err = parts.NextPart(); err != io.EOF {
			t.Fatal("unexpected MIME part", err)
		}
	}
}
